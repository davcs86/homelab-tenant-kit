package kit

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// TestMigration0008AddsCreatedHookPending (kit v1.5.2): on a v1.5.1 database, 0008 adds users.created_hook_pending, not
// null, and leaves every existing user not pending (each ran the user-created hook when created), in both dialects.
func TestMigration0008AddsCreatedHookPending(t *testing.T) {
	want := map[string]string{"sqlite": "created_hook_pending integer not null default 0",
		"postgres": "created_hook_pending boolean not null default false"}
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			ctx := context.Background()
			db := storetest.Open(t, driver)
			s, err := Stream(db.Dialect())
			if err != nil {
				t.Fatal(err)
			}
			old := fstest.MapFS{}
			names, err := fs.Glob(s.FS, "*.sql")
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				if strings.HasPrefix(name, "0008_") {
					continue
				}
				b, err := fs.ReadFile(s.FS, name)
				if err != nil {
					t.Fatal(err)
				}
				old[name] = &fstest.MapFile{Data: b}
			}
			if err := migrate.Run(ctx, db, migrate.Stream{Name: s.Name, FS: old, Dialect: s.Dialect}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Writer().ExecContext(ctx, `INSERT INTO users (id, username, created_at, updated_at)
				VALUES ('u-1', 'ana', 1700000000, 1700000000), ('u-2', 'ben', 1700000001, 1700000001)`); err != nil {
				t.Fatal(err)
			}
			if err := migrate.Run(ctx, db, s); err != nil {
				t.Fatal(err)
			}
			if got := describe(t, db)["users"]; !slices.Contains(got, want[driver]) {
				t.Errorf("users is %q, want it to hold %q", got, want[driver])
			}
			if n := rowsOf(t, db, `SELECT count(*) FROM users WHERE created_hook_pending = FALSE`)[0][0]; n != "2" {
				t.Errorf("%s existing users not pending, want 2", n)
			}
			if v := rowsOf(t, db, `SELECT version FROM tenantkit_schema_version WHERE stream = 'kit'`)[0][0]; v != "8" {
				t.Errorf("kit stream at version %s, want 8", v)
			}
		})
	}
}
