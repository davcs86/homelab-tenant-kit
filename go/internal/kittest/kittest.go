// Package kittest opens a migrated database for the kit's own tests, on each driver in turn.
package kittest

import (
	"context"
	"fmt"
	"os"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/migrate/kit"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// Drivers is the table of drivers every package calling Main runs its whole suite on, in order.
var Drivers = []string{"sqlite", "postgres"}

var driver = Drivers[0]

// Driver is the driver of the pass now running.
func Driver() string { return driver }

// Main runs the package's tests once per driver in Drivers; TestMain calls os.Exit(kittest.Main(m)). A
// PostgreSQL pass without a server is skipped, saying so, or fails under CI (storetest.PostgresServer).
func Main(m *testing.M) int {
	code := 0
	for _, d := range Drivers {
		driver = d
		if _, missing, required := storetest.PostgresServer(); d == "postgres" && missing != "" {
			fmt.Fprintf(os.Stderr, "kittest: driver %s: %s\n", d, missing)
			if required {
				code = 1
			}
			continue
		}
		fmt.Fprintf(os.Stderr, "kittest: driver %s\n", d)
		if c := m.Run(); c != 0 {
			code = c
		}
	}
	return code
}

// RolesYAML is the roles file the kit's tests use, matching the reference service's permissions.
const RolesYAML = `roles:
  reader: [report:read]
  editor: [report:read, report:write]
scopes:
  reports.read: [report:read]
  reports.write: [report:read, report:write]
services:
  billing: [report:read]
`

// AdminRolesYAML adds to RolesYAML a role and a scope with the kit's user-administration permissions, and
// gives the internal service the manage permission, which the admin services must still refuse it.
const AdminRolesYAML = `roles:
  reader: [report:read]
  editor: [report:read, report:write]
  admin:
    description: Manages people, and reads reports
    permissions: [tenantkit_users:read, tenantkit_users:manage, report:read]
scopes:
  reports.read: [report:read]
  reports.write: [report:read, report:write]
  users.read: [tenantkit_users:read]
  users.manage: [tenantkit_users:read, tenantkit_users:manage]
  empty: []
services:
  billing: [report:read]
  internal: [tenantkit_users:read, tenantkit_users:manage]
`

// Roles parses yaml as acl/roles.yaml.
func Roles(t testing.TB, yaml string) acl.RoleSet {
	t.Helper()
	rs, err := acl.LoadRoles(fstest.MapFS{"acl/roles.yaml": {Data: []byte(yaml)}}, "acl/roles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return rs
}

// Open returns a new database of the pass's driver with the kit stream and RolesYAML applied.
func Open(t testing.TB) (*store.DB, acl.RoleSet) {
	t.Helper()
	return OpenWith(t, RolesYAML)
}

// OpenWith is Open with yaml as roles.yaml.
func OpenWith(t testing.TB, yaml string) (*store.DB, acl.RoleSet) {
	t.Helper()
	db := storetest.Open(t, driver)
	rs := Roles(t, yaml)
	Migrate(t, db, rs)
	return db, rs
}

// Migrate runs the kit stream, then applies each set in order as ApplyRoles does.
func Migrate(t testing.TB, db *store.DB, sets ...acl.RoleSet) {
	t.Helper()
	ks, err := kit.Stream(db.Dialect())
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.Run(context.Background(), db, ks); err != nil {
		t.Fatal(err)
	}
	for _, rs := range sets {
		if err := ApplyRoles(context.Background(), db, rs); err != nil {
			t.Fatal(err)
		}
	}
}

// ApplyRoles makes the role tables equal to rs in one transaction, refusing first as CheckDeletions does: the
// generated migrations.Run's last step.
func ApplyRoles(ctx context.Context, db *store.DB, rs acl.RoleSet) (err error) {
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = rs.CheckDeletions(ctx, tx); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, rs.Migration(db.Dialect())); err != nil {
		return err
	}
	return tx.Commit()
}

// NoTableClass is the class store.ErrorClass gives a statement on a table that does not exist, on db's driver.
func NoTableClass(db *store.DB) string {
	return map[string]string{"sqlite": "sqlite_1", "postgres": "sqlstate_42P01"}[db.Dialect()]
}
