package useradmin_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

// TestGuardedRunsTheTxBodiesWithTheTenantsWrites: Guarded runs a tenant's change in one transaction behind the
// last-manager guard, so UnlinkTx, SetDisabledTx and RelinkTx, with the role-loss hook, commit with the tenant's own
// writes or not at all. A later failure in the change rolls every write back, the hook's included; the guard refuses a
// change that leaves no manager; each call writes one audit line naming ids only.
func TestGuardedRunsTheTxBodiesWithTheTenantsWrites(t *testing.T) {
	db, rs, ana := unlinkWorld(t)
	ctx := context.Background()
	var logs bytes.Buffer
	h := &recorder{}
	admin := useradmin.New(db, rs, slog.New(slog.NewJSONHandler(&logs, nil)), useradmin.WithRoleLossHook(h.hook))
	if _, err := db.Writer().Exec(`CREATE TABLE tenant_notes (user_id TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	note := func(tx *sql.Tx, userID string) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO tenant_notes (user_id) VALUES ($1)`, userID)
		return err
	}
	later := errors.New("the tenant's own write failed")
	before := stateOf(t, db, ana)
	bodies := map[string]func(tx *sql.Tx) error{
		"UnlinkTx":      func(tx *sql.Tx) error { return admin.UnlinkTx(ctx, tx, ana, ssoIssuer) },
		"SetDisabledTx": func(tx *sql.Tx) error { return admin.SetDisabledTx(ctx, tx, ana, true) },
		"RelinkTx":      func(tx *sql.Tx) error { return admin.RelinkTx(ctx, tx, ana, ssoIssuer, "s-ana-new") },
	}
	for name, body := range bodies {
		err := admin.Guarded(ctx, useradmin.HostOperator, "RemoveParent", ana, func(tx *sql.Tx) error {
			if err := body(tx); err != nil {
				return err
			}
			if err := note(tx, ana); err != nil {
				return err
			}
			return later
		})
		if !errors.Is(err, later) {
			t.Fatalf("%s: %v, want the tenant's failure", name, err)
		}
		if got := stateOf(t, db, ana); got != before {
			t.Fatalf("%s rolled back: %+v, want %+v", name, got, before)
		}
		if n := count(t, db, `SELECT count(*) FROM users WHERE id = $1 AND disabled = FALSE`, ana) +
			count(t, db, `SELECT count(*) FROM identities WHERE user_id = $1 AND subject = 's-ana'`, ana); n != 2 {
			t.Fatalf("%s rolled back: ana changed", name)
		}
		if n := count(t, db, `SELECT count(*) FROM tenant_notes`); n != 0 {
			t.Fatalf("%s rolled back: %d tenant rows", name, n)
		}
	}
	if len(h.calls) != 2 {
		t.Fatalf("hook calls %+v, want one each from UnlinkTx and SetDisabledTx", h.calls)
	}
	// Committed, the unlink and the tenant's write land together.
	h.calls = nil
	if err := admin.Guarded(ctx, useradmin.UserActor(ana), "RemoveParent", ana, func(tx *sql.Tx) error {
		if err := admin.UnlinkTx(ctx, tx, ana, ssoIssuer); err != nil {
			return err
		}
		return note(tx, ana)
	}); err != nil {
		t.Fatal(err)
	}
	if got := stateOf(t, db, ana); got != (state{}) || count(t, db, `SELECT count(*) FROM tenant_notes`) != 1 || len(h.calls) != 1 {
		t.Fatalf("after the committed unlink: %+v, %d hook calls", got, len(h.calls))
	}
	if roles := rolesOf(t, db, ana); len(roles) != 0 {
		t.Fatalf("roles %v after the unlink", roles)
	}
	// The guard holds for the tenant's change: disabling the last manager is refused and changes nothing.
	var keeperID string
	if err := db.Reader().QueryRow(`SELECT id FROM users WHERE username = 'keeper'`).Scan(&keeperID); err != nil {
		t.Fatal(err)
	}
	if err := admin.Guarded(ctx, useradmin.HostOperator, "RemoveParent", keeperID, func(tx *sql.Tx) error {
		if err := admin.SetDisabledTx(ctx, tx, keeperID, true); err != nil {
			return err
		}
		return note(tx, keeperID)
	}); !errors.Is(err, useradmin.ErrLastManager) {
		t.Fatalf("disabling the last manager: %v", err)
	}
	if n := count(t, db, `SELECT count(*) FROM users WHERE id = $1 AND disabled = FALSE`, keeperID); n != 1 ||
		count(t, db, `SELECT count(*) FROM tenant_notes`) != 1 {
		t.Fatal("a refused change was written")
	}
	var got []auditLine
	for _, l := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
		var a auditLine
		if err := json.Unmarshal(l, &a); err != nil {
			t.Fatal(err)
		}
		got = append(got, a)
	}
	want := []auditLine{
		{"audit", "host", "", "RemoveParent", ana, "error"},
		{"audit", "host", "", "RemoveParent", ana, "error"},
		{"audit", "host", "", "RemoveParent", ana, "error"},
		{"audit", "user", ana, "RemoveParent", ana, "ok"},
		{"audit", "host", "", "RemoveParent", keeperID, "last_manager"},
	}
	if !slices.Equal(got, want) || bytes.Contains(logs.Bytes(), []byte("s-ana")) {
		t.Fatalf("audit lines\n got %+v\nwant %+v", got, want)
	}
}
