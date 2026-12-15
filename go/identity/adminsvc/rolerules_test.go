package adminsvc

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
)

// TestRPCsRefuseRoleRules is the RPCs' row (spec 2026-12-09 §6.9): AssignRole and CreateUser refuse a grant-only role
// as an invalid argument, and a role conflicting with those held (exclusive) as a failed precondition.
func TestRPCsRefuseRoleRules(t *testing.T) {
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
	assign := func(role string) error {
		_, err := e.admin.AssignRole(ctx, req(sessionOf(e.anaTok), &identityv1.AssignRoleRequest{UserId: e.ben, Role: role}))
		return err
	}
	wantCode(t, assign("guardian"), connect.CodeInvalidArgument)
	if err := assign("parent"); err != nil {
		t.Fatal(err)
	}
	wantCode(t, assign("admin"), connect.CodeFailedPrecondition)
	create := func(roles ...string) error {
		_, err := e.admin.CreateUser(ctx, req(sessionOf(e.anaTok), &identityv1.CreateUserRequest{Username: "cid",
			Password: readerPassword, Roles: roles}))
		return err
	}
	wantCode(t, create("guardian"), connect.CodeInvalidArgument)
	wantCode(t, create("admin", "parent"), connect.CodeFailedPrecondition)
	if err := create("parent"); err != nil {
		t.Fatal(err)
	}
}
