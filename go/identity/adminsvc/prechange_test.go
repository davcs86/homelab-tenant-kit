package adminsvc

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/admincli"
	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
	"github.com/davcs86/homelab-tenant-kit/go/identity/sessionsvc"
)

// TestRPCRunsThePreChangeHook: the admin RPCs run the hook WithPreChangeHook gives first inside the transaction of
// SetUserDisabled (disable only), AssignRole, RevokeRole and the last UnlinkIdentity, and its error aborts each (spec
// 2026-12-09 §6.9, G19).
func TestRPCRunsThePreChangeHook(t *testing.T) {
	var ops []string
	var fail error
	e := newEnv(t, sessionsvc.AuthModeLocal, WithPreChangeHook(func(_ context.Context, _ *sql.Tx, c acl.Change) error {
		ops = append(ops, string(c.Op)+" "+c.Role)
		return fail
	}))
	ctx := context.Background()
	as := sessionOf(e.anaTok)
	sam := e.ssoUser(t, "sam", "reader")
	calls := []func() error{
		func() error {
			_, err := e.admin.AssignRole(ctx, req(as, &identityv1.AssignRoleRequest{UserId: e.ben, Role: "editor"}))
			return err
		},
		func() error {
			_, err := e.admin.RevokeRole(ctx, req(as, &identityv1.RevokeRoleRequest{UserId: e.ben, Role: "editor"}))
			return err
		},
		func() error {
			_, err := e.admin.SetUserDisabled(ctx, req(as, &identityv1.SetUserDisabledRequest{UserId: e.ben, Disabled: true}))
			return err
		},
		func() error {
			_, err := e.admin.SetUserDisabled(ctx, req(as, &identityv1.SetUserDisabledRequest{UserId: e.ben, Disabled: false}))
			return err
		},
		func() error {
			_, err := e.admin.UnlinkIdentity(ctx, req(as, &identityv1.UnlinkIdentityRequest{UserId: sam, Issuer: ssoIssuer}))
			return err
		},
	}
	fail = errors.New("the tenant refuses")
	for i, call := range calls[:3] {
		if err := call(); err == nil {
			t.Fatalf("call %d went through a refusing hook", i)
		}
	}
	if _, err := e.admin.UnlinkIdentity(ctx, req(as, &identityv1.UnlinkIdentityRequest{UserId: sam, Issuer: ssoIssuer})); err == nil {
		t.Fatal("an unlink went through a refusing hook")
	}
	if e.disabled(t, e.ben) || e.count(t, `SELECT count(*) FROM identities WHERE user_id = $1 AND issuer <> 'local'`, sam) != 1 {
		t.Fatal("a refusing hook let a change through")
	}
	fail, ops = nil, nil
	for i, call := range calls {
		if err := call(); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if want := []string{"assign editor", "revoke editor", "disable ", "unlink "}; !slices.Equal(ops, want) {
		t.Fatalf("hook calls %q, want %q", ops, want)
	}
}

// TestGrantNoTargetAnswersAsAnUnknownUser is the RPC row (spec 2026-12-09 §6.9): the admin services answer a grant's
// target that acl.GrantTx refuses (acl.ErrNoTarget), and the CLI's refusal of one, with the very bytes of an unknown
// user's answer.
func TestGrantNoTargetAnswersAsAnUnknownUser(t *testing.T) {
	e := newEnvWith(t, `roles:
  reader: [report:read]
  admin: [tenantkit_users:read, tenantkit_users:manage, report:read]
  parent: [report:read]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [parent]}
exclusive:
  - [admin, parent]
`, "local")
	ctx := context.Background()
	_, unknown := e.admin.SetUserDisabled(ctx, req(sessionOf(e.anaTok), &identityv1.SetUserDisabledRequest{UserId: "no-such-user", Disabled: true}))
	wantCode(t, unknown, connect.CodeNotFound)
	var out, errOut bytes.Buffer
	cliErr := admincli.Run(ctx, admincli.Env{DB: e.db, Roles: e.roles, Stdout: &out, Stderr: &errOut},
		[]string{"grant", "ben", "report", "r1", "guardian"})
	for name, err := range map[string]error{"acl.ErrNoTarget": acl.ErrNoTarget, "the CLI's refusal": cliErr} {
		got := e.svc.fail(ctx, "grant", err)
		var ce, ue *connect.Error
		if !errors.As(got, &ce) || !errors.As(unknown, &ue) || ce.Code() != ue.Code() || ce.Message() != ue.Message() ||
			len(ce.Details()) != len(ue.Details()) {
			t.Errorf("%s answers %v, want %v as for an unknown user", name, got, unknown)
		}
	}
}
