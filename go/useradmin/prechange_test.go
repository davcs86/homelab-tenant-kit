package useradmin_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

// preChangeWorld is a database with a manager, a local reader, two single sign-on readers (one also holding a second
// identity) and an Admin whose pre-change and role-loss hooks log, in order, what they were called with and what their
// transaction showed them.
type preChangeWorld struct {
	db       *store.DB
	admin    *useradmin.Admin
	ana      string // local, reader
	sso, two string // single sign-on; two also holds an identity from a second issuer
	events   []string
	fail     error
}

func newPreChangeWorld(t *testing.T) *preChangeWorld {
	t.Helper()
	db, rs := kittest.OpenWith(t, kittest.AdminRolesYAML)
	w := &preChangeWorld{db: db}
	create(t, db, "keeper", "admin")
	w.ana = create(t, db, "ana", "reader")
	plain := useradmin.New(db, rs, nil)
	w.sso = signIn(t, plain, "s-sso", "t-reader")
	w.two = signIn(t, plain, "s-two", "t-reader")
	if _, err := db.Writer().Exec(`INSERT INTO identities (user_id, issuer, subject) VALUES ($1, 'ldap', 'e-two')`, w.two); err != nil {
		t.Fatal(err)
	}
	pre := func(ctx context.Context, tx *sql.Tx, c acl.Change) error {
		// What the transaction shows the hook: the user's disabled flag, their identities other than local, their
		// assignments of c.Role and their grants of it on c's resource, all as they were before the change.
		var disabled bool
		var identities, assignments, grants int
		if err := tx.QueryRowContext(ctx, `SELECT disabled FROM users WHERE id = $1`, c.UserID).Scan(&disabled); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM identities WHERE user_id = $1 AND issuer <> 'local'`,
			c.UserID).Scan(&identities); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM assignments WHERE user_id = $1 AND role = $2`,
			c.UserID, c.Role).Scan(&assignments); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM grants WHERE user_id = $1 AND role = $2 AND resource_type = $3
			AND resource_id = $4`, c.UserID, c.Role, c.ResourceType, c.ResourceID).Scan(&grants); err != nil {
			return err
		}
		// The hook writes through tx; an error rolls its write back with the change.
		if _, err := tx.ExecContext(ctx, `UPDATE users SET updated_at = 4242 WHERE id = $1`, c.UserID); err != nil {
			return err
		}
		w.events = append(w.events, fmt.Sprintf("pre %s %s %s %s %s disabled=%t identities=%d assignments=%d grants=%d",
			c.Op, w.name(c.UserID), c.Role, c.ResourceType, c.ResourceID, disabled, identities, assignments, grants))
		return w.fail
	}
	loss := func(ctx context.Context, tx *sql.Tx, userID string, oldRoles, newRoles []string) error {
		w.events = append(w.events, "roleloss "+w.name(userID))
		return nil
	}
	w.admin = useradmin.New(db, rs, nil, useradmin.WithPreChangeHook(pre), useradmin.WithRoleLossHook(loss))
	return w
}

func (w *preChangeWorld) name(id string) string {
	return map[string]string{w.ana: "ana", w.sso: "sso", w.two: "two"}[id]
}

func (w *preChangeWorld) want(t *testing.T, step string, want ...string) {
	t.Helper()
	if !slices.Equal(w.events, want) {
		t.Fatalf("%s: hook calls\n%q\nwant\n%q", step, w.events, want)
	}
	w.events = nil
}

// TestPreChangeRunsFirstOnEachPath: the pre-change hook runs first, inside the change's transaction, on a disable (before
// the role-loss hook), an assignment, a revocation, a grant, an ungrant and an unlink of the user's last single sign-on
// or directory identity (before the role-loss hook), each seeing the state before the change, also through Guarded's Tx
// forms; an enable, and an unlink that leaves another such identity or removes nothing, do not run it (spec 2026-12-09
// §6.9, decision 26, G19).
func TestPreChangeRunsFirstOnEachPath(t *testing.T) {
	w := newPreChangeWorld(t)
	ctx := context.Background()
	host := useradmin.HostOperator
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	ok(w.admin.SetDisabled(ctx, host, w.ana, true))
	w.want(t, "disable", "pre disable ana    disabled=false identities=0 assignments=0 grants=0", "roleloss ana")
	ok(w.admin.SetDisabled(ctx, host, w.ana, false))
	w.want(t, "enable")
	ok(w.admin.AssignRole(ctx, host, w.ana, "editor"))
	w.want(t, "assign", "pre assign ana editor   disabled=false identities=0 assignments=0 grants=0")
	ok(w.admin.RevokeRole(ctx, host, w.ana, "editor"))
	w.want(t, "revoke", "pre revoke ana editor   disabled=false identities=0 assignments=1 grants=0")
	ok(w.admin.Grant(ctx, host, w.ana, "report", "r1", "editor"))
	w.want(t, "grant", "pre grant ana editor report r1 disabled=false identities=0 assignments=0 grants=0")
	ok(w.admin.Ungrant(ctx, host, w.ana, "report", "r1", "editor"))
	w.want(t, "ungrant", "pre ungrant ana editor report r1 disabled=false identities=0 assignments=0 grants=1")

	ok(w.admin.Unlink(ctx, host, w.two, ssoIssuer))
	w.want(t, "an unlink leaving another identity")
	ok(w.admin.Unlink(ctx, host, w.sso, "ldap"))
	w.want(t, "an unlink removing nothing")
	ok(w.admin.Unlink(ctx, host, w.sso, ssoIssuer))
	w.want(t, "the last unlink", "pre unlink sso    disabled=false identities=1 assignments=0 grants=0", "roleloss sso")

	// The Tx forms a tenant runs in Guarded's change.
	ok(w.admin.Guarded(ctx, host, "UnlinkIdentity", w.two, func(tx *sql.Tx) error { return w.admin.UnlinkTx(ctx, tx, w.two, "ldap") }))
	w.want(t, "UnlinkTx", "pre unlink two    disabled=false identities=1 assignments=0 grants=0", "roleloss two")
	ok(w.admin.Guarded(ctx, host, "SetUserDisabled", w.two, func(tx *sql.Tx) error { return w.admin.SetDisabledTx(ctx, tx, w.two, true) }))
	w.want(t, "SetDisabledTx", "pre disable two    disabled=false identities=0 assignments=0 grants=0", "roleloss two")
}

// TestPreChangeErrorRollsBack: a pre-change hook's error aborts each change: nothing it or the change wrote stays, the
// role-loss hook does not run, and the operation returns the hook's error.
func TestPreChangeErrorRollsBack(t *testing.T) {
	w := newPreChangeWorld(t)
	ctx := context.Background()
	host := useradmin.HostOperator
	addSession(t, w.db, w.sso, "h-sso")
	if err := w.admin.Grant(ctx, host, w.ana, "report", "r1", "reader"); err != nil {
		t.Fatal(err)
	}
	if err := w.admin.AssignRole(ctx, host, w.ana, "editor"); err != nil {
		t.Fatal(err)
	}
	w.events = nil
	w.fail = errors.New("the tenant refuses")
	snapshot := func() string {
		t.Helper()
		var b []string
		for _, q := range []string{
			`SELECT count(*) FROM users WHERE disabled = TRUE`,
			`SELECT count(*) FROM users WHERE updated_at = 4242`,
			`SELECT count(*) FROM identities WHERE issuer <> 'local'`,
			`SELECT count(*) FROM directory_roles`,
			`SELECT count(*) FROM assignments`,
			`SELECT count(*) FROM grants`,
			`SELECT count(*) FROM sessions`,
		} {
			b = append(b, fmt.Sprint(count(t, w.db, q)))
		}
		return fmt.Sprint(b)
	}
	before := snapshot()
	for name, change := range map[string]func() error{
		"disable": func() error { return w.admin.SetDisabled(ctx, host, w.sso, true) },
		"assign":  func() error { return w.admin.AssignRole(ctx, host, w.ana, "admin") },
		"revoke":  func() error { return w.admin.RevokeRole(ctx, host, w.ana, "editor") },
		"grant":   func() error { return w.admin.Grant(ctx, host, w.ana, "report", "r2", "editor") },
		"ungrant": func() error { return w.admin.Ungrant(ctx, host, w.ana, "report", "r1", "reader") },
		"unlink":  func() error { return w.admin.Unlink(ctx, host, w.sso, ssoIssuer) },
		"UnlinkTx in Guarded": func() error {
			return w.admin.Guarded(ctx, host, "UnlinkIdentity", w.sso, func(tx *sql.Tx) error {
				return w.admin.UnlinkTx(ctx, tx, w.sso, ssoIssuer)
			})
		},
	} {
		if err := change(); !errors.Is(err, w.fail) {
			t.Errorf("%s with a refusing hook: %v", name, err)
		}
		if after := snapshot(); after != before {
			t.Errorf("%s with a refusing hook changed %s to %s", name, before, after)
		}
		if len(w.events) != 1 || w.events[0][:4] != "pre " {
			t.Errorf("%s: hook calls %q, want the pre-change hook alone", name, w.events)
		}
		w.events = nil
	}
}
