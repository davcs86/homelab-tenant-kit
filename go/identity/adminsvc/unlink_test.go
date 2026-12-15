package adminsvc

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/sessionsvc"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

const ssoIssuer = "https://sso.example.test"

// ssoUser adds a single sign-on user name whose last sign-in gave roles, with one session, and returns their id.
func (e *env) ssoUser(t *testing.T, name string, roles ...string) string {
	t.Helper()
	ctx := context.Background()
	id, err := identity.CreateExternal(ctx, e.db, name, ssoIssuer, "sub-"+name)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := acl.SetDirectoryRoles(ctx, tx, id, roles); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Writer().Exec(`INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, 9e9)`,
		"h-"+id, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := e.db.Reader().QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestUnlinkAndRelinkIdentity: UnlinkIdentity and RelinkIdentity act as the CLI's unlink and relink (useradmin): an
// unlink of the last directory identity runs the role-loss hook, clears the roles and ends the sessions; relink keeps
// the roles. Refusals map to their codes, and no log line names a subject.
func TestUnlinkAndRelinkIdentity(t *testing.T) {
	var calls [][]string
	e := newEnv(t, sessionsvc.AuthModeLocal, WithRoleLossHook(func(ctx context.Context, tx *sql.Tx, userID string, oldRoles, newRoles []string) error {
		calls = append(calls, append([]string{userID}, oldRoles...))
		return nil
	}))
	ctx := context.Background()
	as := sessionOf(e.anaTok)
	dora := e.ssoUser(t, "dora", "editor")
	relink := func(user, issuer, subject string) error {
		_, err := e.admin.RelinkIdentity(ctx, req(as, &identityv1.RelinkIdentityRequest{UserId: user, Issuer: issuer, Subject: subject}))
		return err
	}
	unlink := func(user, issuer string) error {
		_, err := e.admin.UnlinkIdentity(ctx, req(as, &identityv1.UnlinkIdentityRequest{UserId: user, Issuer: issuer}))
		return err
	}
	if err := relink(dora, ssoIssuer, "sub-dora-new"); err != nil {
		t.Fatal(err)
	}
	if id, err := identity.FindUser(ctx, e.db, identity.Result{Issuer: ssoIssuer, Subject: "sub-dora-new"}); err != nil || id != dora {
		t.Fatalf("relinked: %q, %v", id, err)
	}
	if roles, err := acl.UserRoles(ctx, e.db, dora); err != nil || !slices.Equal(roles, []string{"editor"}) {
		t.Fatalf("roles after the relink %v, %v", roles, err)
	}
	e.ssoUser(t, "eve", "reader")
	wantCode(t, relink(dora, ssoIssuer, "sub-eve"), connect.CodeAlreadyExists)
	wantCode(t, relink(e.ben, ssoIssuer, "sub-ben"), connect.CodeNotFound)
	wantCode(t, relink("no-such-user", ssoIssuer, "sub-x"), connect.CodeNotFound)
	wantCode(t, relink(e.ben, identity.LocalIssuer, "ben"), connect.CodeInvalidArgument)
	wantCode(t, relink(dora, ssoIssuer, ""), connect.CodeInvalidArgument)
	wantCode(t, unlink(dora, identity.LocalIssuer), connect.CodeInvalidArgument)
	wantCode(t, unlink("no-such-user", ssoIssuer), connect.CodeNotFound)
	if len(calls) != 0 {
		t.Fatalf("hook calls %v before any unlink", calls)
	}
	if err := unlink(dora, ssoIssuer); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !slices.Equal(calls[0], []string{dora, "editor"}) {
		t.Fatalf("hook calls %v, want dora's with old [editor]", calls)
	}
	if n := e.count(t, `SELECT count(*) FROM sessions WHERE user_id = $1`, dora) +
		e.count(t, `SELECT count(*) FROM identities WHERE user_id = $1`, dora) +
		e.count(t, `SELECT count(*) FROM directory_roles WHERE user_id = $1`, dora); n != 0 {
		t.Fatalf("%d sessions, identities and roles left after the unlink", n)
	}
	for _, line := range strings.Split(e.logs.String(), "\n") {
		if strings.Contains(line, "sub-dora") || strings.Contains(line, "sub-eve") {
			t.Fatalf("a log line names a subject: %s", line)
		}
	}
	if !strings.Contains(e.logs.String(), `"action":"UnlinkIdentity"`) || !strings.Contains(e.logs.String(), `"action":"RelinkIdentity"`) {
		t.Fatalf("no audit lines: %s", e.logs.String())
	}
}

// TestUnlinkRefusesTheLastAdministrator: an unlink that would leave no manager is refused as a disable is, with the
// last-manager detail, changing nothing; relink of the last manager goes through, keeping the role.
func TestUnlinkRefusesTheLastAdministrator(t *testing.T) {
	// Under oidc a local administrator counts for nothing: dm, a directory administrator, is the last manager.
	e := newEnv(t, sessionsvc.AuthModeOIDC)
	ctx := context.Background()
	dm := e.ssoUser(t, "dm", "admin")
	_, err := e.admin.UnlinkIdentity(ctx, req(sessionOf(e.anaTok), &identityv1.UnlinkIdentityRequest{UserId: dm, Issuer: ssoIssuer}))
	lastManager(t, err)
	if n := e.count(t, `SELECT count(*) FROM identities WHERE user_id = $1`, dm) + e.count(t, `SELECT count(*) FROM sessions WHERE user_id = $1`, dm); n != 2 {
		t.Fatalf("a refused unlink changed dm: %d identities and sessions, want 2", n)
	}
	if _, err := e.admin.RelinkIdentity(ctx, req(sessionOf(e.anaTok), &identityv1.RelinkIdentityRequest{UserId: dm, Issuer: ssoIssuer,
		Subject: "sub-dm-new"})); err != nil {
		t.Fatalf("relink of the last manager: %v", err)
	}
	if roles, err := acl.UserRoles(ctx, e.db, dm); err != nil || !slices.Equal(roles, []string{"admin"}) {
		t.Fatalf("roles after the relink %v, %v", roles, err)
	}
	// The CLI's operations refuse it alike.
	err = useradmin.New(e.db, e.roles, nil, useradmin.WithoutLocalSignIn()).Unlink(ctx, useradmin.HostOperator, dm, ssoIssuer)
	if !errors.Is(err, useradmin.ErrLastManager) {
		t.Fatalf("the CLI's unlink of the last manager: %v", err)
	}
}
