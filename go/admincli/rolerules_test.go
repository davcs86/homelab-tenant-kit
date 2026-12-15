package admincli_test

import (
	"errors"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
)

// TestAssignAndCreateRefuseRoleRules is the CLI's row (spec 2026-12-09 §6.9): assign refuses a grant-only role and the
// partner of an exclusive role the user holds; create (one role) refuses a grant-only role and creates no user.
func TestAssignAndCreateRefuseRoleRules(t *testing.T) {
	db, rs := kittest.OpenWith(t, `roles:
  admin: [tenantkit_users:read, tenantkit_users:manage]
  parent: [report:read]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [parent]}
exclusive:
  - [admin, parent]
`)
	c := &cli{db: db, rs: rs}
	c.must(t, pw+"\n", "create", "pam", "--role", "parent")
	if err := c.run("", "assign", "pam", "guardian"); !errors.Is(err, acl.ErrGrantOnly) {
		t.Fatalf("assign a grant-only role: %v", err)
	}
	if err := c.run("", "assign", "pam", "admin"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("assign the exclusive partner: %v", err)
	}
	if err := c.run(pw+"\n", "create", "gil", "--role", "guardian"); !errors.Is(err, acl.ErrGrantOnly) {
		t.Fatalf("create with a grant-only role: %v", err)
	}
	if n := c.users(t); n != 1 {
		t.Fatalf("%d users, want 1", n)
	}
}
