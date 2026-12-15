package acl_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// familyRoles is happybabytracker's access model in the reference service's permissions (spec 2026-12-09 §6.9, §8.3):
// guardian and caregiver are given only by a grant, to a parent; admin and parent are exclusive, so admin can never
// hold a grant; viewer is neither.
const familyRoles = `roles:
  admin: [tenantkit_users:read, tenantkit_users:manage]
  parent: [audit:read]
  guardian: [report:read, report:write]
  caregiver: [report:read]
  viewer: [audit:read]
grant_only:
  guardian: {holders: [parent]}
  caregiver: {holders: [parent]}
exclusive:
  - [admin, parent]
resource_types:
  report: {deny_as_not_found: true}
`

func TestLoadRolesRefusesBadRoleRules(t *testing.T) {
	const roles = "roles: {a: [x:read], b: [x:read], g: [x:write]}\n"
	for name, yaml := range map[string]string{
		"grant_only names no role":     roles + "grant_only: {z: {holders: [a]}}\n",
		"grant_only without holders":   roles + "grant_only: {g: {holders: []}}\n",
		"grant_only unknown key":       roles + "grant_only: {g: {holders: [a], owner: [b]}}\n",
		"holder names no role":         roles + "grant_only: {g: {holders: [z]}}\n",
		"holder is grant-only":         roles + "grant_only: {g: {holders: [a]}, b: {holders: [g]}}\n",
		"holder holds itself":          roles + "grant_only: {g: {holders: [g]}}\n",
		"exclusive of one":             roles + "exclusive: [[a]]\n",
		"exclusive of three":           roles + "exclusive: [[a, b, g]]\n",
		"exclusive with itself":        roles + "exclusive: [[a, a]]\n",
		"exclusive names no role":      roles + "exclusive: [[a, z]]\n",
		"exclusive with a grant-only":  roles + "grant_only: {g: {holders: [a]}}\nexclusive: [[b, g]]\n",
		"exclusive not a list of list": roles + "exclusive: [a, b]\n",
	} {
		if _, err := load(yaml); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := load(familyRoles); err != nil {
		t.Fatal(err)
	}
}

// TestRoleRules: what roles.yaml's grant_only and exclusive make of a role set (spec 2026-12-09 §6.9).
func TestRoleRules(t *testing.T) {
	rs := kittest.Roles(t, familyRoles)
	if !rs.IsGrantOnly("guardian") || !rs.IsGrantOnly("caregiver") || rs.IsGrantOnly("parent") || rs.IsGrantOnly("nope") {
		t.Fatal("grant_only not read")
	}
	// GroupRoles ignores a grant-only role: no directory group gives one.
	if got := rs.GroupRoles("fam-", []string{"fam-guardian", "fam-parent", "fam-caregiver"}); !slices.Equal(got, []string{"parent"}) {
		t.Fatalf("GroupRoles = %v, want [parent]", got)
	}
	for _, tc := range []struct {
		roles, want []string
	}{
		{nil, nil},
		{[]string{"parent"}, []string{"parent"}},
		{[]string{"admin", "viewer"}, []string{"admin", "viewer"}},
		// A principal holding both of an exclusive pair holds neither; a grant-only role is never held globally.
		{[]string{"admin", "parent", "viewer"}, []string{"viewer"}},
		{[]string{"guardian", "parent"}, []string{"parent"}},
	} {
		if got := rs.Effective(tc.roles); !slices.Equal(got, tc.want) {
			t.Errorf("Effective(%v) = %v, want %v", tc.roles, got, tc.want)
		}
	}
	for _, tc := range []struct {
		roles []string
		want  error
	}{
		{[]string{"parent", "viewer"}, nil},
		{[]string{"admin"}, nil},
		{[]string{"parent", "guardian"}, acl.ErrGrantOnly},
		{[]string{"admin", "parent"}, acl.ErrRoleConflict},
	} {
		if err := rs.CheckRoles(tc.roles); !errors.Is(err, tc.want) || (tc.want == nil) != (err == nil) {
			t.Errorf("CheckRoles(%v) = %v, want %v", tc.roles, err, tc.want)
		}
	}
	// Without grant_only and exclusive nothing changes.
	plain := kittest.Roles(t, kittest.RolesYAML)
	if got := plain.Effective([]string{"editor", "reader"}); !slices.Equal(got, []string{"editor", "reader"}) {
		t.Fatalf("without rules Effective = %v", got)
	}
	if err := plain.CheckRoles([]string{"editor", "reader"}); err != nil {
		t.Fatal(err)
	}
}

// TestResourceTypeProblemsAllowAGrantOnlyRole: a grant-only role may hold what a deny_as_not_found type's methods use,
// since only a grant gives it; any other role is still refused (spec 2026-12-09 §6.9).
func TestResourceTypeProblemsAllowAGrantOnlyRole(t *testing.T) {
	uses := []acl.MethodUse{{Permission: "report:read", ResourceType: "report"}, {Permission: "report:write", ResourceType: "report"}}
	if got := kittest.Roles(t, familyRoles).ResourceTypeProblems(uses); len(got) > 0 {
		t.Fatalf("grant-only roles refused: %q", got)
	}
	rs := kittest.Roles(t, `roles:
  parent: [report:read]
  guardian: [report:read, report:write]
grant_only:
  guardian: {holders: [parent]}
resource_types:
  report: {deny_as_not_found: true}
`)
	want := []string{`role "parent" holds report:read, which methods of resource type "report" use; ` +
		`report answers NotFound for no grant (deny_as_not_found), so only a grant may give them`}
	if got := rs.ResourceTypeProblems(uses); !slices.Equal(got, want) {
		t.Fatalf("problems:\n%q\nwant:\n%q", got, want)
	}
}

// familyDB is familyRoles applied to a new database.
func familyDB(t *testing.T) (*store.DB, acl.RoleSet) {
	t.Helper()
	return kittest.OpenWith(t, familyRoles)
}

// TestHeldRoles: a role that can never hold grants (admin, exclusive with every holder role) counts as not held while
// its holder holds any grant, and the set is then conflicted (spec 2026-12-09 §6.9, decision 26).
func TestHeldRoles(t *testing.T) {
	db, rs := familyDB(t)
	ctx := context.Background()
	admin, granted, viewer := newUser(t, db, "admin1"), newUser(t, db, "admin2"), newUser(t, db, "viewer1")
	ok(t, acl.Grant(ctx, db, granted, "report", "r1", "guardian"))
	ok(t, acl.Grant(ctx, db, viewer, "report", "r1", "caregiver"))
	for _, tc := range []struct {
		name, user string
		roles      []string
		want       []string
		conflicted bool
	}{
		{"admin without a grant", admin, []string{"admin"}, []string{"admin"}, false},
		{"admin holding a grant", granted, []string{"admin"}, nil, true},
		{"admin and parent", admin, []string{"admin", "parent"}, nil, true},
		{"not a holder, holding a grant", viewer, []string{"viewer"}, []string{"viewer"}, false},
		{"a grant-only role by assignment", admin, []string{"caregiver"}, nil, false},
	} {
		got, err := rs.HeldRoles(ctx, db.Reader(), tc.user, tc.roles)
		ok(t, err)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: HeldRoles = %v, want %v", tc.name, got, tc.want)
		}
		c, err := rs.Conflicted(ctx, db.Reader(), tc.user, tc.roles)
		ok(t, err)
		if c != tc.conflicted {
			t.Errorf("%s: Conflicted = %v, want %v", tc.name, c, tc.conflicted)
		}
	}
	// Without rules no role is dropped and nothing conflicts, whatever the grants.
	plain := kittest.Roles(t, kittest.RolesYAML)
	if got, err := plain.HeldRoles(ctx, db.Reader(), granted, []string{"admin", "parent"}); err != nil || !slices.Equal(got, []string{"admin", "parent"}) {
		t.Fatalf("without rules HeldRoles = %v, %v", got, err)
	}
}

// TestAssignRefusesRoleRules is the store's row: RoleSet.Assign refuses a grant-only role, the partner of a held
// exclusive role, and a role that can never hold grants to a user holding one; each refusal writes nothing.
func TestAssignRefusesRoleRules(t *testing.T) {
	db, rs := familyDB(t)
	ctx := context.Background()
	u, holder := newUser(t, db, "pat"), newUser(t, db, "gil")
	if err := rs.Assign(ctx, db, u, "guardian"); !errors.Is(err, acl.ErrGrantOnly) {
		t.Fatalf("grant-only role: %v, want ErrGrantOnly", err)
	}
	ok(t, rs.Assign(ctx, db, u, "parent"))
	ok(t, rs.Assign(ctx, db, u, "parent")) // holding it already is not an error
	if err := rs.Assign(ctx, db, u, "admin"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("exclusive partner: %v, want ErrRoleConflict", err)
	}
	ok(t, rs.Assign(ctx, db, u, "viewer"))
	ok(t, acl.Grant(ctx, db, holder, "report", "r1", "guardian"))
	if err := rs.Assign(ctx, db, holder, "admin"); !errors.Is(err, acl.ErrRoleConflict) {
		t.Fatalf("admin to a grant holder: %v, want ErrRoleConflict", err)
	}
	if err := rs.Assign(ctx, db, u, "nope"); !errors.Is(err, acl.ErrUnknownRole) {
		t.Fatalf("unknown role: %v", err)
	}
	if got := rows(t, db, `SELECT user_id || ' ' || role FROM assignments ORDER BY role`); !slices.Equal(got, []string{u + " parent", u + " viewer"}) {
		t.Fatalf("assignments %v", got)
	}
}
