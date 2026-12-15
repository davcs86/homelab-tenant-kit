package kit

import (
	"context"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// before0005 is the kit stream as v1.3.0 shipped it: 0001 to 0004.
func before0005(t *testing.T, dialect string) migrate.Stream {
	t.Helper()
	s, err := Stream(dialect)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	for _, name := range []string{"0001_identity.sql", "0002_access_token_ids.sql", "0003_directory_roles.sql", "0004_directory.sql"} {
		b, err := fs.ReadFile(s.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	return migrate.Stream{Name: s.Name, FS: old, Dialect: dialect}
}

// TestKitMigration0005AddsUpdatedAt: 0005 adds users.updated_at, Unix seconds like created_at, not null, in both
// dialects (Phase 5b OQ-7, the owner's decision of 2026-12-12).
func TestKitMigration0005AddsUpdatedAt(t *testing.T) {
	want := map[string]string{"sqlite": "updated_at integer not null default 0", "postgres": "updated_at integer not null default 0"}
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			db := storetest.Open(t, driver)
			s, err := Stream(db.Dialect())
			if err != nil {
				t.Fatal(err)
			}
			if err := migrate.Run(context.Background(), db, s); err != nil {
				t.Fatal(err)
			}
			if got := describe(t, db)["users"]; !slices.Contains(got, want[driver]) {
				t.Errorf("%s: users is %q, want it to hold %q", driver, got, want[driver])
			}
		})
	}
}

// TestMigration0005SetsUpdatedAtToCreatedAt: a v1.3.0 database's users get updated_at equal to their created_at, every
// other column of theirs unchanged, and the full kit stream runs on to version 6.
func TestMigration0005SetsUpdatedAtToCreatedAt(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			ctx := context.Background()
			db := storetest.Open(t, driver)
			if err := migrate.Run(ctx, db, before0005(t, db.Dialect())); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Writer().ExecContext(ctx, `INSERT INTO users (id, username, created_at, checked_at, signed_in_at)
				VALUES ('u-1', 'ana', 1700000000, 1700000100, 1700000200), ('u-2', 'ben', 1700000001, NULL, NULL)`); err != nil {
				t.Fatal(err)
			}
			const q = `SELECT id, username, CAST(created_at AS TEXT), coalesce(CAST(checked_at AS TEXT), '-'),
				coalesce(CAST(signed_in_at AS TEXT), '-') FROM users ORDER BY id`
			before := rowsOf(t, db, q)
			s, err := Stream(db.Dialect())
			if err != nil {
				t.Fatal(err)
			}
			if err := migrate.Run(ctx, db, s); err != nil {
				t.Fatal(err)
			}
			if after := rowsOf(t, db, q); !slices.EqualFunc(before, after, slices.Equal) {
				t.Errorf("users %q before 0005, %q after", before, after)
			}
			got := rowsOf(t, db, `SELECT id, CAST(updated_at AS TEXT) FROM users ORDER BY id`)
			want := [][]string{{"u-1", "1700000000"}, {"u-2", "1700000001"}}
			if !slices.EqualFunc(got, want, slices.Equal) {
				t.Errorf("updated_at %q, want %q", got, want)
			}
			if v := rowsOf(t, db, `SELECT version FROM tenantkit_schema_version WHERE stream = 'kit'`)[0][0]; v != "6" {
				t.Errorf("kit stream at version %s, want 6", v)
			}
		})
	}
}
