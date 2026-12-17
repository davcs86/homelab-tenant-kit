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

// want0004 is what kit migration 0004 leaves, as SQLite describes it (spec 2026-12-09 decision 20, decision 26, §6.8;
// plan Task 9): the identity's LLDAP user id and resolved entryUUID, the user's last successful check and last sign-in,
// one pending cleanup per person, the people a held periodic pass would have revoked, and the cleanup runner's
// suspension. Columns a table had before 0004 are left out.
var want0004 = schema{
	"identities": {"directory_user_id text null", "entry_uuid text null"},
	"users":      {"checked_at integer null", "signed_in_at integer null"},
	"tenantkit_role_cleanup": {"check held IN (0, 1)", "due_at integer not null", "failures integer not null default 0",
		"fk(user_id) users(id) CASCADE", "held integer not null default 0", "lost_roles text not null",
		"old_roles text not null", "pk(user_id)", "ran_at integer null", "user_id text not null"},
	"tenantkit_directory_hold": {"fk(user_id) users(id) CASCADE", "held_at integer not null", "pk(user_id)",
		"user_id text not null"},
	"tenantkit_cleanup_runner": {"changed_at integer not null", "check id = 1", "check suspended IN (0, 1)",
		"id integer not null", "pk(id)", "suspended integer not null"},
}

// TestKitMigration0004Columns: in both dialects 0004 adds exactly these columns, types and constraints; PostgreSQL holds
// held and suspended as booleans, as it does users.disabled (TestKitMigrationsEquivalentAcrossDialects).
func TestKitMigration0004Columns(t *testing.T) {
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
			got := describe(t, db)
			for table, want := range want0004 {
				have := slices.Clone(got[table])
				if driver == "postgres" {
					have = without(t, driver, table, have, dialectOnly["postgres"][table])
					for i, d := range have {
						if s, ok := sameAs[table][d]; ok {
							have[i] = s
						}
					}
					want = slices.DeleteFunc(slices.Clone(want), func(d string) bool {
						return slices.Contains(dialectOnly["sqlite"][table], d)
					})
				}
				for _, d := range want {
					if !slices.Contains(have, d) {
						t.Errorf("%s: %s lacks %q: %q", driver, table, d, have)
					}
				}
				if table != "users" && table != "identities" && len(have) != len(want) {
					t.Errorf("%s: %s is %q, want only %q", driver, table, have, want)
				}
			}
		})
	}
}

// before0004 is the kit stream as v1.2 shipped it: 0001 to 0003.
func before0004(t *testing.T, dialect string) migrate.Stream {
	t.Helper()
	s, err := Stream(dialect)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	for _, name := range []string{"0001_identity.sql", "0002_access_token_ids.sql", "0003_directory_roles.sql"} {
		b, err := fs.ReadFile(s.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	return migrate.Stream{Name: s.Name, FS: old, Dialect: dialect}
}

// TestMigrationKeepsExistingRows: a v1.2 database holding users, identities, sessions, roles, assignments, directory
// roles, grants and access tokens migrates to 0004 with every row intact; the new columns are NULL and the new tables
// empty.
func TestMigrationKeepsExistingRows(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			ctx := context.Background()
			db := storetest.Open(t, driver)
			if err := migrate.Run(ctx, db, before0004(t, db.Dialect())); err != nil {
				t.Fatal(err)
			}
			disabled := map[string]string{"sqlite": "1", "postgres": "TRUE"}[db.Dialect()]
			for _, q := range []string{
				`INSERT INTO users (id, username, disabled, created_at) VALUES ('u-1', 'ana', ` + disabled + `, 1700000000), ('u-2', 'ben', ` +
					map[string]string{"sqlite": "0", "postgres": "FALSE"}[db.Dialect()] + `, 1700000001)`,
				`INSERT INTO identities (user_id, issuer, subject, secret_hash) VALUES ('u-1', 'local', 'u-1', 'hash-1'),
					('u-1', 'https://sso.example.test', 'sub-1', NULL), ('u-2', 'ldap', 'uuid-2', NULL)`,
				`INSERT INTO sessions (token_hash, user_id, source, expires_at) VALUES ('t-1', 'u-1', 'local', 1800000000)`,
				`INSERT INTO roles (name) VALUES ('admin'), ('reader')`,
				`INSERT INTO role_permissions (role, permission) VALUES ('admin', 'tenantkit_users:manage')`,
				`INSERT INTO assignments (user_id, role) VALUES ('u-1', 'admin')`,
				`INSERT INTO directory_roles (user_id, role) VALUES ('u-2', 'reader')`,
				`INSERT INTO grants (user_id, resource_type, resource_id, role) VALUES ('u-1', 'report', 'r-1', 'reader')`,
				`INSERT INTO access_tokens (id, token_hash, user_id, name, scopes, expires_at)
					VALUES ('a-1', 'h-1', 'u-1', 'laptop', 'reports', 1800000000)`,
			} {
				if _, err := db.Writer().ExecContext(ctx, q); err != nil {
					t.Fatalf("%s: %v", q, err)
				}
			}
			dump := func() map[string][][]string {
				out := map[string][][]string{}
				for table, q := range map[string]string{
					"users":            `SELECT id, username, disabled, created_at FROM users ORDER BY id`,
					"identities":       `SELECT user_id, issuer, subject, coalesce(secret_hash, '-') FROM identities ORDER BY user_id, issuer`,
					"sessions":         `SELECT token_hash, user_id, source, expires_at FROM sessions`,
					"roles":            `SELECT name FROM roles ORDER BY name`,
					"role_permissions": `SELECT role, permission FROM role_permissions`,
					"assignments":      `SELECT user_id, role FROM assignments`,
					"directory_roles":  `SELECT user_id, role FROM directory_roles`,
					"grants":           `SELECT user_id, resource_type, resource_id, role FROM grants`,
					"access_tokens":    `SELECT id, token_hash, user_id, name, scopes, expires_at FROM access_tokens`,
				} {
					out[table] = rowsOf(t, db, q)
				}
				return out
			}
			before := dump()
			s, err := Stream(db.Dialect())
			if err != nil {
				t.Fatal(err)
			}
			if err := migrate.Run(ctx, db, s); err != nil {
				t.Fatal(err)
			}
			after := dump()
			for table, rows := range before {
				if len(rows) == 0 || !slices.EqualFunc(rows, after[table], slices.Equal) {
					t.Errorf("%s: %q before 0004, %q after", table, rows, after[table])
				}
			}
			for _, q := range []string{
				`SELECT count(*) FROM identities WHERE directory_user_id IS NOT NULL OR entry_uuid IS NOT NULL`,
				`SELECT count(*) FROM users WHERE checked_at IS NOT NULL OR signed_in_at IS NOT NULL`,
				`SELECT count(*) FROM tenantkit_role_cleanup`,
				`SELECT count(*) FROM tenantkit_directory_hold`,
				`SELECT count(*) FROM tenantkit_cleanup_runner`,
			} {
				if n := rowsOf(t, db, q)[0][0]; n != "0" {
					t.Errorf("%s: %s, want 0", q, n)
				}
			}
			// The full stream runs past 0004 to the latest kit migration, 0008 (created_hook_pending).
			if v := rowsOf(t, db, `SELECT version FROM tenantkit_schema_version WHERE stream = 'kit'`)[0][0]; v != "8" {
				t.Errorf("kit stream at version %s, want 8", v)
			}
			// A user's deletion takes their pending cleanup and hold with it.
			if _, err := db.Writer().ExecContext(ctx, `INSERT INTO tenantkit_role_cleanup (user_id, lost_roles, old_roles, due_at)
				VALUES ('u-2', 'reader', 'reader', 1700086400)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Writer().ExecContext(ctx, `INSERT INTO tenantkit_directory_hold (user_id, held_at) VALUES ('u-2', 1700000000)`); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Writer().ExecContext(ctx, `DELETE FROM users WHERE id = 'u-2'`); err != nil {
				t.Fatal(err)
			}
			for _, table := range []string{"tenantkit_role_cleanup", "tenantkit_directory_hold"} {
				if n := rowsOf(t, db, `SELECT count(*) FROM `+table)[0][0]; n != "0" {
					t.Errorf("%s keeps %s rows of a deleted user", table, n)
				}
			}
		})
	}
}

// TestCleanupRunnerHoldsOneRow: the runner's suspension is one row, id 1; held and suspended take only false and true.
func TestCleanupRunnerHoldsOneRow(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			ctx := context.Background()
			db := storetest.Open(t, driver)
			s, err := Stream(db.Dialect())
			if err != nil {
				t.Fatal(err)
			}
			if err := migrate.Run(ctx, db, s); err != nil {
				t.Fatal(err)
			}
			w := db.Writer()
			if _, err := w.ExecContext(ctx, `INSERT INTO users (id, username, created_at) VALUES ('u-1', 'ana', 1700000000)`); err != nil {
				t.Fatal(err)
			}
			// SQLite holds false and true as 0 and 1 under a CHECK; PostgreSQL as booleans.
			if db.Dialect() == "sqlite" {
				for _, q := range []string{
					`INSERT INTO tenantkit_cleanup_runner (id, suspended, changed_at) VALUES (1, 2, 1700000000)`,
					`INSERT INTO tenantkit_role_cleanup (user_id, lost_roles, old_roles, due_at, held) VALUES ('u-1', 'a', 'a', 1, 2)`,
				} {
					if _, err := w.ExecContext(ctx, q); err == nil {
						t.Errorf("%s was accepted", q)
					}
				}
			}
			if _, err := w.ExecContext(ctx, `INSERT INTO tenantkit_cleanup_runner (id, suspended, changed_at) VALUES (1, $1, 1700000000)`, true); err != nil {
				t.Fatal(err)
			}
			var suspended bool
			if err := db.Reader().QueryRowContext(ctx, `SELECT suspended FROM tenantkit_cleanup_runner WHERE id = 1`).Scan(&suspended); err != nil || !suspended {
				t.Fatalf("suspended %v, %v; want true", suspended, err)
			}
			if _, err := w.ExecContext(ctx, `INSERT INTO tenantkit_cleanup_runner (id, suspended, changed_at) VALUES (2, $1, 1700000000)`, false); err == nil {
				t.Error("a second runner row was accepted")
			}
			if _, err := w.ExecContext(ctx, `INSERT INTO tenantkit_role_cleanup (user_id, lost_roles, old_roles, due_at, held) VALUES ('u-1', 'a', 'a', 1, $1)`, true); err != nil {
				t.Fatal(err)
			}
			var failures int
			var held bool
			if err := db.Reader().QueryRowContext(ctx, `SELECT failures, held FROM tenantkit_role_cleanup WHERE user_id = 'u-1'`).Scan(&failures, &held); err != nil || failures != 0 || !held {
				t.Fatalf("failures %d, held %v, %v; want 0 and true", failures, held, err)
			}
		})
	}
}
