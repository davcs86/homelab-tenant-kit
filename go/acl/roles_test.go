package acl_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

func load(yaml string) (acl.RoleSet, error) {
	return acl.LoadRoles(fstest.MapFS{"acl/roles.yaml": {Data: []byte(yaml)}}, "acl/roles.yaml")
}

func TestLoadRolesRefusesBadFiles(t *testing.T) {
	for name, yaml := range map[string]string{
		"no roles":           "roles: {}\n",
		"unknown key":        "roles: {a: [x:read]}\nextra: {}\n",
		"bad role name":      "roles: {\"a'; DROP TABLE users; --\": [x:read]}\n",
		"bad permission":     "roles: {a: [\"x:read'\"]}\n",
		"permission no verb": "roles: {a: [report]}\n",
		"bad scope name":     "roles: {a: [x:read]}\nscopes: {\"A B\": [x:read]}\n",
		"bad service perm":   "roles: {a: [x:read]}\nservices: {billing: [nope]}\n",
		"duplicate perm":     "roles: {a: [x:read, x:read]}\n",
		"not yaml":           "roles: [\n",
		"bad retired name":   "roles: {a: [x:read]}\nretired_roles: [\"B C\"]\n",
		"unknown type key":   "roles: {a: [x:read]}\nresource_types: {kid: {hide: true}}\n",
		"unknown role key":   "roles: {a: {permissions: [x:read], says: Reads}}\n",
		"described bad perm": "roles: {a: {description: Reads, permissions: [read]}}\n",
		"two-line words":     "roles: {a: {description: \"Reads\\nand writes\", permissions: [x:read]}}\n",
		"words without text": "roles: {a: {description: \" \", permissions: [x:read]}}\n",
	} {
		if _, err := load(yaml); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := acl.LoadRoles(fstest.MapFS{}, "acl/roles.yaml"); err == nil {
		t.Error("missing file accepted")
	}
}

func TestLoadRolesReadsAllSections(t *testing.T) {
	rs := kittest.Roles(t, kittest.RolesYAML)
	if !rs.HasScope("reports.read") || rs.HasScope("reports.admin") {
		t.Fatal("scopes not read")
	}
	m := rs.Migration("sqlite")
	for _, want := range []string{"'reader'", "'editor'", "'report:write'"} {
		if !strings.Contains(m, want) {
			t.Errorf("migration lacks %s:\n%s", want, m)
		}
	}
}

// A role is its permissions, or a mapping that also says what the role allows; both forms stand in one file, and the
// words change neither the permissions nor the migration.
func TestARoleMaySayWhatItAllows(t *testing.T) {
	plain := kittest.Roles(t, "roles:\n  editor: [report:read, report:write]\n  reader: [report:read]\n")
	rs := kittest.Roles(t, `roles:
  editor:
    description: Reads and writes reports
    permissions: [report:read, report:write]
  reader: [report:read]
`)
	if got := rs.Description("editor"); got != "Reads and writes reports" {
		t.Errorf("editor's description %q", got)
	}
	for _, name := range []string{"reader", "unknown"} {
		if got := rs.Description(name); got != "" {
			t.Errorf("%s's description %q, want none", name, got)
		}
	}
	if got, want := rs.Roles(), plain.Roles(); !maps.EqualFunc(got, want, slices.Equal[[]string]) {
		t.Errorf("roles %v, want %v", got, want)
	}
	for _, driver := range []string{"sqlite", "postgres"} {
		if rs.Migration(driver) != plain.Migration(driver) {
			t.Errorf("%s: a description changes the migration", driver)
		}
	}
}

func TestPermissionsAreTheRolesUnionNarrowedByScopes(t *testing.T) {
	rs := kittest.Roles(t, kittest.RolesYAML)
	for _, tc := range []struct {
		roles, scopes, want []string
	}{
		{nil, nil, []string{}},
		{[]string{"reader", "editor"}, nil, []string{"report:read", "report:write"}},
		{[]string{"editor"}, []string{"reports.read"}, []string{"report:read"}},
		{[]string{"unknown"}, nil, []string{}},
	} {
		if got := rs.Permissions(tc.roles, tc.scopes); !slices.Equal(got, tc.want) {
			t.Errorf("roles %v scopes %v: got %v, want %v", tc.roles, tc.scopes, got, tc.want)
		}
	}
}

func rows(t *testing.T, db *store.DB, q string, args ...any) []string {
	t.Helper()
	r, err := db.Reader().QueryContext(context.Background(), q, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var out []string
	for r.Next() {
		var s string
		if err := r.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func newUser(t *testing.T, db *store.DB, username string) string {
	t.Helper()
	id, err := local.Create(context.Background(), db, username, strings.Repeat("p", 16))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRoleMigrationIsIdempotentAndKeepsAssignments(t *testing.T) {
	ctx := context.Background()
	db, rs := kittest.Open(t)
	u := newUser(t, db, "ana")
	for _, r := range []string{"reader", "editor"} {
		if err := acl.Assign(ctx, db, u, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := acl.Grant(ctx, db, u, "report", "r1", "editor"); err != nil {
		t.Fatal(err)
	}

	// editor loses write and reader, which ana holds, is retired; a new role appears.
	next := kittest.Roles(t, "roles:\n  editor: [report:read]\n  auditor: [audit:read]\nretired_roles: [reader]\n")
	kittest.Migrate(t, db, rs, next)
	if _, err := db.Writer().ExecContext(ctx, next.Migration(db.Dialect())); err != nil {
		t.Fatalf("re-running the role migration: %v", err)
	}

	if got := rows(t, db, "SELECT name FROM roles ORDER BY name"); !slices.Equal(got, []string{"auditor", "editor"}) {
		t.Errorf("roles = %v", got)
	}
	if got := rows(t, db, "SELECT role || '=' || permission FROM role_permissions ORDER BY 1"); !slices.Equal(got, []string{"auditor=audit:read", "editor=report:read"}) {
		t.Errorf("role permissions = %v", got)
	}
	if got := rows(t, db, "SELECT role FROM assignments WHERE user_id = $1", u); !slices.Equal(got, []string{"editor"}) {
		t.Errorf("assignments = %v, want the kept role only", got)
	}
	if got := rows(t, db, "SELECT role FROM grants WHERE user_id = $1", u); !slices.Equal(got, []string{"editor"}) {
		t.Errorf("grants = %v", got)
	}
}

func TestAssignRefusesUnknownRole(t *testing.T) {
	db, _ := kittest.Open(t)
	u := newUser(t, db, "ana")
	if err := acl.Assign(context.Background(), db, u, "owner"); err == nil {
		t.Fatal("unknown role assigned")
	}
	if err := acl.Grant(context.Background(), db, u, "report", "r1", "owner"); err == nil {
		t.Fatal("unknown role granted")
	}
}

// TestGroupRoles: only groups named <prefix><role> for a role in the set map; others are ignored.
func TestGroupRoles(t *testing.T) {
	rs := kittest.Roles(t, kittest.RolesYAML)
	got := rs.GroupRoles("ref-", []string{"ref-reader", "other-editor", "ref-", "ref-nope", "editor", "ref-editor", "ref-reader", "REF-editor"})
	if !slices.Equal(got, []string{"editor", "reader"}) {
		t.Fatalf("GroupRoles = %v, want [editor reader]", got)
	}
	if got := rs.GroupRoles("ref-", nil); len(got) != 0 {
		t.Fatalf("GroupRoles(no groups) = %v", got)
	}
	// Alone, another tenant's groups, a group named like a bare role and the tenant's access group grant nothing.
	if got := rs.GroupRoles("ref-", []string{"other-editor", "other-ref-reader", "reader", "ref", "xref-reader"}); len(got) != 0 {
		t.Fatalf("GroupRoles(other groups only) = %v", got)
	}
}

// renamed is RolesYAML with reader renamed viewer.
const renamed = "roles:\n  viewer: [report:read]\n  editor: [report:read, report:write]\n"

// holdReader gives a new user reader by grant, assignment or directory role; it returns the user's id.
func holdReader(t *testing.T, db *store.DB, username, how string) string {
	t.Helper()
	ctx := context.Background()
	u := newUser(t, db, username)
	var err error
	switch how {
	case "grants":
		err = acl.Grant(ctx, db, u, "report", "r1", "reader")
	case "assignments":
		err = acl.Assign(ctx, db, u, "reader")
	case "directory_roles":
		tx, txErr := db.Writer().BeginTx(ctx, nil)
		if txErr != nil {
			t.Fatal(txErr)
		}
		if err = acl.SetDirectoryRoles(ctx, tx, u, []string{"reader"}); err == nil {
			err = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// refusesRename holds reader one way, renames it, and wants the refusal to name it and its count, changing nothing.
func refusesRename(t *testing.T, how string) {
	t.Helper()
	db, _ := kittest.Open(t)
	holdReader(t, db, "ana", how)
	err := kittest.ApplyRoles(context.Background(), db, kittest.Roles(t, renamed))
	if !errors.Is(err, acl.ErrRoleInUse) || !strings.Contains(err.Error(), `"reader"`) || !strings.Contains(err.Error(), how+" 1") {
		t.Fatalf("err %v, want ErrRoleInUse naming reader and %s 1", err, how)
	}
	if got := rows(t, db, "SELECT name FROM roles ORDER BY name"); !slices.Equal(got, []string{"editor", "reader"}) {
		t.Errorf("roles = %v, want them unchanged", got)
	}
	if got := rows(t, db, "SELECT role FROM "+how); !slices.Equal(got, []string{"reader"}) {
		t.Errorf("%s = %v, want reader kept", how, got)
	}
}

func TestRenamedRoleWithGrantsRefuses(t *testing.T) { refusesRename(t, "grants") }

func TestRenamedRoleWithAssignmentsRefuses(t *testing.T) { refusesRename(t, "assignments") }

func TestRenamedRoleWithDirectoryRolesRefuses(t *testing.T) { refusesRename(t, "directory_roles") }

func TestRetiredRoleIsDeletedWithItsRows(t *testing.T) {
	db, _ := kittest.Open(t)
	for _, how := range []string{"grants", "assignments", "directory_roles"} {
		holdReader(t, db, "holder-"+strings.ReplaceAll(how, "_", "-"), how)
	}
	next := kittest.Roles(t, renamed+"retired_roles: [reader]\n")
	if got := next.Retired(); !slices.Equal(got, []string{"reader"}) {
		t.Fatalf("Retired() = %v", got)
	}
	if err := kittest.ApplyRoles(context.Background(), db, next); err != nil {
		t.Fatal(err)
	}
	if got := rows(t, db, "SELECT name FROM roles ORDER BY name"); !slices.Equal(got, []string{"editor", "viewer"}) {
		t.Errorf("roles = %v", got)
	}
	for _, table := range []string{"grants", "assignments", "directory_roles"} {
		if got := rows(t, db, "SELECT role FROM "+table); len(got) != 0 {
			t.Errorf("%s = %v, want the retired role's rows deleted", table, got)
		}
	}
}

func TestUnheldRoleIsDeletedSilently(t *testing.T) {
	db, _ := kittest.Open(t)
	u := newUser(t, db, "ana")
	if err := acl.Assign(context.Background(), db, u, "editor"); err != nil {
		t.Fatal(err)
	}
	if err := kittest.ApplyRoles(context.Background(), db, kittest.Roles(t, renamed)); err != nil {
		t.Fatal(err)
	}
	if got := rows(t, db, "SELECT name FROM roles ORDER BY name"); !slices.Equal(got, []string{"editor", "viewer"}) {
		t.Errorf("roles = %v", got)
	}
}

func TestRetiredRoleMayNotStayInRoles(t *testing.T) {
	_, err := load("roles:\n  reader: [report:read]\n  editor: [report:write]\nretired_roles: [reader]\n")
	if err == nil || !strings.Contains(err.Error(), `"reader"`) || !strings.Contains(err.Error(), "retired_roles") {
		t.Fatalf("err %v, want a refusal naming reader and retired_roles", err)
	}
	if rs := kittest.Roles(t, kittest.RolesYAML); len(rs.Retired()) != 0 {
		t.Fatalf("Retired() = %v without retired_roles", rs.Retired())
	}
}

func TestRefusalNamesNoUser(t *testing.T) {
	db, _ := kittest.Open(t)
	var who []string
	for _, how := range []string{"grants", "assignments", "directory_roles"} {
		name := "person-" + strings.ReplaceAll(how, "_", "-")
		who = append(who, name, holdReader(t, db, name, how))
	}
	err := kittest.ApplyRoles(context.Background(), db, kittest.Roles(t, renamed))
	if !errors.Is(err, acl.ErrRoleInUse) || !strings.Contains(err.Error(), `"reader" (grants 1, assignments 1, directory_roles 1)`) {
		t.Fatalf("err %v, want ErrRoleInUse with reader's counts", err)
	}
	for _, w := range who {
		if strings.Contains(err.Error(), w) {
			t.Errorf("the refusal names %q: %v", w, err)
		}
	}
}

// TestResourceTypes: roles.yaml's resource_types names the types that answer NotFound for no grant (spec §6.9).
func TestResourceTypes(t *testing.T) {
	rs := kittest.Roles(t, kittest.RolesYAML+"resource_types:\n  report: {deny_as_not_found: true}\n  invoice: {}\n")
	if !rs.DeniesAsNotFound("report") || rs.DeniesAsNotFound("invoice") || rs.DeniesAsNotFound("kid") || rs.DeniesAsNotFound("") {
		t.Fatal("deny_as_not_found not read per type")
	}
	if kittest.Roles(t, kittest.RolesYAML).DeniesAsNotFound("report") {
		t.Fatal("a roles.yaml without resource_types hides a type")
	}
}

// TestResourceTypeProblems: a role that holds a permission a method of a deny_as_not_found type uses is refused; only
// a grant may give one (spec §6.9). Until grant_only exists, every role is such a role.
func TestResourceTypeProblems(t *testing.T) {
	rs := kittest.Roles(t, `roles:
  reader: [report:read]
  editor: [report:read, report:write]
  auditor: [audit:read, invoice:read]
resource_types:
  report: {deny_as_not_found: true}
  invoice: {}
`)
	uses := []acl.MethodUse{
		{Permission: "report:read", ResourceType: "report"},
		{Permission: "report:write", ResourceType: "report"},
		{Permission: "invoice:read", ResourceType: "invoice"},
		{Permission: "audit:read"},
	}
	want := []string{
		`role "editor" holds report:read, report:write, which methods of resource type "report" use; ` +
			`report answers NotFound for no grant (deny_as_not_found), so only a grant may give them`,
		`role "reader" holds report:read, which methods of resource type "report" use; ` +
			`report answers NotFound for no grant (deny_as_not_found), so only a grant may give them`,
	}
	if got := rs.ResourceTypeProblems(uses); !slices.Equal(got, want) {
		t.Fatalf("problems:\n%q\nwant:\n%q", got, want)
	}
	if got := kittest.Roles(t, kittest.RolesYAML).ResourceTypeProblems(uses); len(got) > 0 {
		t.Fatalf("without resource_types: %q", got)
	}
}
