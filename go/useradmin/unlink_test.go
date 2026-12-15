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
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

const ssoIssuer = "https://sso.example.test"

// hookCall is one call of the role-loss hook, with what the transaction showed it.
type hookCall struct {
	userID     string
	old, new   []string
	identities int
}

// recorder is a role-loss hook that records its calls and returns fail.
type recorder struct {
	calls []hookCall
	fail  error
}

func (r *recorder) hook(ctx context.Context, tx *sql.Tx, userID string, oldRoles, newRoles []string) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM identities WHERE user_id = $1 AND issuer <> 'local'`, userID).Scan(&n); err != nil {
		return err
	}
	r.calls = append(r.calls, hookCall{userID, oldRoles, newRoles, n})
	return r.fail
}

func addSession(t *testing.T, db *store.DB, userID, hash string) {
	t.Helper()
	if _, err := db.Writer().Exec(`INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, 9e9)`,
		hash, userID); err != nil {
		t.Fatal(err)
	}
}

func pendingRecord(t *testing.T, db *store.DB, userID string, lost, held []string) {
	t.Helper()
	tx, err := db.Writer().BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := directory.Record(context.Background(), tx, userID, lost, held, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func rolesOf(t *testing.T, db *store.DB, userID string) []string {
	t.Helper()
	roles, err := acl.UserRoles(context.Background(), db, userID)
	if err != nil {
		t.Fatal(err)
	}
	return roles
}

// state is what an unlink may change of one user.
type state struct {
	identities, directoryRoles, assignments, sessions, pending int
}

func stateOf(t *testing.T, db *store.DB, userID string) state {
	t.Helper()
	return state{
		identities:     count(t, db, `SELECT count(*) FROM identities WHERE user_id = $1 AND issuer <> 'local'`, userID),
		directoryRoles: count(t, db, `SELECT count(*) FROM directory_roles WHERE user_id = $1`, userID),
		assignments:    count(t, db, `SELECT count(*) FROM assignments WHERE user_id = $1`, userID),
		sessions:       count(t, db, `SELECT count(*) FROM sessions WHERE user_id = $1`, userID),
		pending:        count(t, db, `SELECT count(*) FROM tenantkit_role_cleanup WHERE user_id = $1 AND ran_at IS NULL`, userID),
	}
}

// unlinkWorld is a tenant with a local administrator, and ana: a single sign-on user holding editor and reader, an
// assignment the directory hides, a session, and a pending cleanup of admin.
func unlinkWorld(t *testing.T) (db *store.DB, rs acl.RoleSet, ana string) {
	t.Helper()
	db, rs = kittest.OpenWith(t, kittest.AdminRolesYAML)
	create(t, db, "keeper", "admin")
	ana = signIn(t, useradmin.New(db, rs, nil), "s-ana", "t-editor", "t-reader")
	if _, err := db.Writer().Exec(`INSERT INTO assignments (user_id, role) VALUES ($1, 'admin')`, ana); err != nil {
		t.Fatal(err)
	}
	addSession(t, db, ana, "h-ana")
	pendingRecord(t, db, ana, []string{"admin"}, []string{"admin", "reader"})
	return db, rs, ana
}

// TestUnlinkLastIdentityRunsHookAndClearsRoles: removing the last non-local identity runs, in the unlink's transaction,
// the role-loss hook with the current roles joined with the pending record's old set and none as the new (spec
// 2026-12-09 decision 26); clears directory_roles and assignments, so the user holds no role; deletes the pending
// record; and ends the sessions. The audit line names ids only.
func TestUnlinkLastIdentityRunsHookAndClearsRoles(t *testing.T) {
	db, rs, ana := unlinkWorld(t)
	var logs bytes.Buffer
	h := &recorder{}
	admin := useradmin.New(db, rs, slog.New(slog.NewJSONHandler(&logs, nil)), useradmin.WithRoleLossHook(h.hook))
	if err := admin.Unlink(context.Background(), useradmin.HostOperator, ana, ssoIssuer); err != nil {
		t.Fatal(err)
	}
	if len(h.calls) != 1 || h.calls[0].userID != ana || !slices.Equal(h.calls[0].old, []string{"admin", "editor", "reader"}) ||
		len(h.calls[0].new) != 0 || h.calls[0].identities != 0 {
		t.Fatalf("hook calls %+v, want one for ana with old [admin editor reader], none new, the identity gone", h.calls)
	}
	if got := stateOf(t, db, ana); got != (state{}) {
		t.Fatalf("after the unlink: %+v, want nothing left", got)
	}
	if roles := rolesOf(t, db, ana); len(roles) != 0 {
		t.Fatalf("roles %v after the unlink, want none", roles)
	}
	var l auditLine
	if err := json.Unmarshal(logs.Bytes(), &l); err != nil {
		t.Fatalf("%v: %q", err, logs.String())
	}
	if l.Action != "UnlinkIdentity" || l.Target != ana || l.Outcome != "ok" || bytes.Contains(logs.Bytes(), []byte("s-ana")) {
		t.Fatalf("audit line %s", logs.String())
	}
}

// TestUnlinkHookErrorAborts: a hook error aborts the last-identity unlink: the identity, the roles, the assignment, the
// session and the pending record stay.
func TestUnlinkHookErrorAborts(t *testing.T) {
	db, rs, ana := unlinkWorld(t)
	before := stateOf(t, db, ana)
	fail := errors.New("the tenant's cleanup failed")
	h := &recorder{fail: fail}
	err := useradmin.New(db, rs, nil, useradmin.WithRoleLossHook(h.hook)).Unlink(context.Background(), useradmin.HostOperator, ana, ssoIssuer)
	if !errors.Is(err, fail) || len(h.calls) != 1 {
		t.Fatalf("unlink with a failing hook: %v, %d calls", err, len(h.calls))
	}
	if got := stateOf(t, db, ana); got != before {
		t.Fatalf("after an aborted unlink: %+v, want %+v", got, before)
	}
	if roles := rolesOf(t, db, ana); !slices.Equal(roles, []string{"editor", "reader"}) {
		t.Fatalf("roles %v after an aborted unlink", roles)
	}
}

// TestUnlinkOtherIdentityKeepsRoles: an unlink that leaves another non-local identity only ends the sessions: the roles
// and the pending record stay, and no hook runs.
func TestUnlinkOtherIdentityKeepsRoles(t *testing.T) {
	db, rs, ana := unlinkWorld(t)
	tx, err := db.Writer().BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := identity.Link(context.Background(), tx, ana, "ldap", "uuid-ana"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	h := &recorder{}
	if err := useradmin.New(db, rs, nil, useradmin.WithRoleLossHook(h.hook)).Unlink(context.Background(), useradmin.HostOperator, ana, ssoIssuer); err != nil {
		t.Fatal(err)
	}
	if len(h.calls) != 0 {
		t.Fatalf("hook calls %+v, want none", h.calls)
	}
	if got, want := stateOf(t, db, ana), (state{identities: 1, directoryRoles: 2, assignments: 1, pending: 1}); got != want {
		t.Fatalf("after the unlink: %+v, want %+v", got, want)
	}
	if roles := rolesOf(t, db, ana); !slices.Equal(roles, []string{"editor", "reader"}) {
		t.Fatalf("roles %v, want [editor reader]", roles)
	}
}

// TestUnlinkNothingEndsSessionsOnly: an unlink that removes nothing, as legacy allows (an issuer the user holds no
// identity from, or a local-only user), ends the sessions and changes nothing else; no hook runs.
func TestUnlinkNothingEndsSessionsOnly(t *testing.T) {
	db, rs, ana := unlinkWorld(t)
	h := &recorder{}
	admin := useradmin.New(db, rs, nil, useradmin.WithRoleLossHook(h.hook))
	if err := admin.Unlink(context.Background(), useradmin.HostOperator, ana, "https://other.example.test"); err != nil {
		t.Fatal(err)
	}
	if got, want := stateOf(t, db, ana), (state{identities: 1, directoryRoles: 2, assignments: 1, pending: 1}); got != want {
		t.Fatalf("after an unlink removing nothing: %+v, want %+v", got, want)
	}
	bo := create(t, db, "bo", "reader")
	addSession(t, db, bo, "h-bo")
	if err := admin.Unlink(context.Background(), useradmin.HostOperator, bo, ssoIssuer); err != nil {
		t.Fatal(err)
	}
	if got, want := stateOf(t, db, bo), (state{assignments: 1}); got != want {
		t.Fatalf("a local user after an unlink: %+v, want %+v", got, want)
	}
	if len(h.calls) != 0 {
		t.Fatalf("hook calls %+v, want none", h.calls)
	}
	if err := admin.Unlink(context.Background(), useradmin.HostOperator, "no-such-user", ssoIssuer); !errors.Is(err, identity.ErrNoUser) {
		t.Fatalf("an unknown user: %v", err)
	}
	if err := admin.Unlink(context.Background(), useradmin.HostOperator, bo, identity.LocalIssuer); !errors.Is(err, identity.ErrLocalIssuer) {
		t.Fatalf("the local issuer: %v", err)
	}
}

// TestUnlinkBehindLastManagerGuard: unlinking the last manager's identity is refused, changing nothing; with a second
// manager it goes through.
func TestUnlinkBehindLastManagerGuard(t *testing.T) {
	db, rs := kittest.OpenWith(t, kittest.AdminRolesYAML)
	ctx := context.Background()
	h := &recorder{}
	admin := useradmin.New(db, rs, nil, useradmin.WithRoleLossHook(h.hook))
	dm := signIn(t, admin, "s-dm", "t-admin")
	addSession(t, db, dm, "h-dm")
	before := stateOf(t, db, dm)
	if err := admin.Unlink(ctx, useradmin.HostOperator, dm, ssoIssuer); !errors.Is(err, useradmin.ErrLastManager) {
		t.Fatalf("unlinking the last manager: %v", err)
	}
	if got := stateOf(t, db, dm); got != before {
		t.Fatalf("a refused unlink changed %+v to %+v", before, got)
	}
	signIn(t, admin, "s-dn", "t-admin")
	if err := admin.Unlink(ctx, useradmin.HostOperator, dm, ssoIssuer); err != nil {
		t.Fatalf("unlinking one of two managers: %v", err)
	}
	if got := stateOf(t, db, dm); got != (state{}) {
		t.Fatalf("after the unlink: %+v", got)
	}
}

// TestRelinkKeepsRolesAndCheckTime: relink replaces the user's identity from the issuer with the new subject in one
// transaction, keeping their roles, their sessions, any pending record and their last successful check (G24); it runs
// no hook, and the guard cannot trip, even for the last manager. A refusal changes nothing.
func TestRelinkKeepsRolesAndCheckTime(t *testing.T) {
	db, rs := kittest.OpenWith(t, kittest.AdminRolesYAML)
	ctx := context.Background()
	h := &recorder{fail: errors.New("no hook may run")}
	var logs bytes.Buffer
	admin := useradmin.New(db, rs, slog.New(slog.NewJSONHandler(&logs, nil)), useradmin.WithRoleLossHook(h.hook))
	dm := signIn(t, admin, "s-dm", "t-admin", "t-reader")
	addSession(t, db, dm, "h-dm")
	pendingRecord(t, db, dm, []string{"editor"}, []string{"editor"})
	if _, err := db.Writer().Exec(`UPDATE users SET checked_at = 123 WHERE id = $1`, dm); err != nil {
		t.Fatal(err)
	}
	before := stateOf(t, db, dm)
	logs.Reset()
	if err := admin.Relink(ctx, useradmin.HostOperator, dm, ssoIssuer, "s-dm-new"); err != nil {
		t.Fatal(err)
	}
	if got := stateOf(t, db, dm); got != before {
		t.Fatalf("after the relink: %+v, want %+v", got, before)
	}
	if roles := rolesOf(t, db, dm); !slices.Equal(roles, []string{"admin", "reader"}) {
		t.Fatalf("roles %v after the relink", roles)
	}
	if n := count(t, db, `SELECT count(*) FROM users WHERE id = $1 AND checked_at = 123`, dm); n != 1 {
		t.Fatal("the relink changed the last successful check")
	}
	if len(h.calls) != 0 {
		t.Fatalf("hook calls %+v, want none", h.calls)
	}
	var l auditLine
	if err := json.Unmarshal(logs.Bytes(), &l); err != nil {
		t.Fatalf("%v: %q", err, logs.String())
	}
	if l.Action != "RelinkIdentity" || l.Target != dm || l.Outcome != "ok" || bytes.Contains(logs.Bytes(), []byte("s-dm")) {
		t.Fatalf("audit line %s", logs.String())
	}
	// Refusals: no identity from the issuer, a subject another user holds, the local issuer, an unknown user.
	bo := create(t, db, "bo", "reader")
	signIn(t, admin, "s-cy", "t-reader")
	for name, c := range map[string]struct {
		user, issuer, subject string
		want                  error
	}{
		"no identity from the issuer": {bo, ssoIssuer, "s-bo", useradmin.ErrNoIdentity},
		"a subject another holds":     {dm, ssoIssuer, "s-cy", identity.ErrIdentityTaken},
		"the local issuer":            {bo, identity.LocalIssuer, "bo", identity.ErrLocalIssuer},
		"an unknown user":             {"no-such-user", ssoIssuer, "s-x", identity.ErrNoUser},
	} {
		if err := admin.Relink(ctx, useradmin.HostOperator, c.user, c.issuer, c.subject); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM identities WHERE user_id = $1 AND issuer = $2 AND subject = 's-dm-new'`, dm, ssoIssuer); n != 1 {
		t.Fatal("a refused relink changed dm's identity")
	}
}

// TestRelinkNewIdentityHasNoRecordedIDs: the new identity has no recorded LLDAP user id and no entryUUID, so the person
// is resolved afresh; the old subject no longer finds the user, the new one does.
func TestRelinkNewIdentityHasNoRecordedIDs(t *testing.T) {
	db, rs := kittest.OpenWith(t, kittest.AdminRolesYAML)
	ctx := context.Background()
	admin := useradmin.New(db, rs, nil)
	ana := signIn(t, admin, "s-ana", "t-reader")
	if _, err := db.Writer().Exec(`UPDATE identities SET entry_uuid = 'uuid-ana' WHERE user_id = $1`, ana); err != nil {
		t.Fatal(err)
	}
	if err := admin.Relink(ctx, useradmin.HostOperator, ana, ssoIssuer, "s-ana-new"); err != nil {
		t.Fatal(err)
	}
	var dirID, uuid sql.NullString
	if err := db.Reader().QueryRow(`SELECT directory_user_id, entry_uuid FROM identities WHERE user_id = $1 AND issuer = $2`,
		ana, ssoIssuer).Scan(&dirID, &uuid); err != nil {
		t.Fatal(err)
	}
	if dirID.Valid || uuid.Valid {
		t.Fatalf("the new identity holds directory user id %v and entryUUID %v, want neither", dirID, uuid)
	}
	if _, err := identity.FindUser(ctx, db, identity.Result{Issuer: ssoIssuer, Subject: "s-ana"}); !errors.Is(err, identity.ErrNoUser) {
		t.Fatalf("the old subject: %v", err)
	}
	if id, err := identity.FindUser(ctx, db, identity.Result{Issuer: ssoIssuer, Subject: "s-ana-new"}); err != nil || id != ana {
		t.Fatalf("the new subject: %q, %v", id, err)
	}
}
