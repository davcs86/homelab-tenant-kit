package kit

import (
	"context"
	"io/fs"
	"regexp"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// before0006 is the kit stream as v1.3.5 shipped it: 0001 to 0005.
func before0006(t *testing.T, dialect string) migrate.Stream {
	t.Helper()
	s, err := Stream(dialect)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	for _, name := range []string{"0001_identity.sql", "0002_access_token_ids.sql", "0003_directory_roles.sql",
		"0004_directory.sql", "0005_users_updated_at.sql"} {
		b, err := fs.ReadFile(s.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: b}
	}
	return migrate.Stream{Name: s.Name, FS: old, Dialect: dialect}
}

var sessionID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// TestMigration0006GivesSessionsMetadata: on a v1.3.5 database with sessions, 0006 keeps every session and its columns,
// gives each a distinct random id, no device label, and a creation and last use 12 hours before its expiry (v1.3.5's
// only lifetime), in both dialects (spec 2026-12-09 G17, §6.8 :466-468; Phase 6 Task A2). The full kit stream runs on to 7.
func TestMigration0006GivesSessionsMetadata(t *testing.T) {
	want := []string{"id text not null", "device_label text null", "created_at integer not null",
		"last_seen_at integer not null", "unique(id)"}
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			ctx := context.Background()
			db := storetest.Open(t, driver)
			if err := migrate.Run(ctx, db, before0006(t, db.Dialect())); err != nil {
				t.Fatal(err)
			}
			w := db.Writer()
			if _, err := w.ExecContext(ctx, `INSERT INTO users (id, username, created_at, updated_at)
				VALUES ('u-1', 'ana', 1700000000, 1700000000), ('u-2', 'ben', 1700000001, 1700000001)`); err != nil {
				t.Fatal(err)
			}
			if _, err := w.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, source, expires_at)
				VALUES ('h-1', 'u-1', 'local', 1700043200), ('h-2', 'u-1', 'https://sso.example.test', 1700050000),
				('h-3', 'u-2', 'local', 1700060000)`); err != nil {
				t.Fatal(err)
			}
			const q = `SELECT token_hash, user_id, source, CAST(expires_at AS TEXT) FROM sessions ORDER BY token_hash`
			before := rowsOf(t, db, q)
			s, err := Stream(db.Dialect())
			if err != nil {
				t.Fatal(err)
			}
			if err := migrate.Run(ctx, db, s); err != nil {
				t.Fatal(err)
			}
			if after := rowsOf(t, db, q); !slices.EqualFunc(before, after, slices.Equal) {
				t.Errorf("sessions %q before 0006, %q after", before, after)
			}
			got := rowsOf(t, db, `SELECT token_hash, coalesce(device_label, '-'), CAST(created_at AS TEXT),
				CAST(last_seen_at AS TEXT) FROM sessions ORDER BY token_hash`)
			wantRows := [][]string{{"h-1", "-", "1700000000", "1700000000"}, {"h-2", "-", "1700006800", "1700006800"},
				{"h-3", "-", "1700016800", "1700016800"}}
			if !slices.EqualFunc(got, wantRows, slices.Equal) {
				t.Errorf("metadata %q, want %q", got, wantRows)
			}
			ids := map[string]bool{}
			for _, r := range rowsOf(t, db, `SELECT id FROM sessions`) {
				if !sessionID.MatchString(r[0]) || ids[r[0]] {
					t.Errorf("session id %q is not 32 lowercase hex characters, or is repeated", r[0])
				}
				ids[r[0]] = true
			}
			table := describe(t, db)["sessions"]
			for _, d := range want {
				if !slices.Contains(table, d) {
					t.Errorf("sessions is %q, want it to hold %q", table, d)
				}
			}
			for _, d := range []string{"index(user_id)", "index(expires_at)"} {
				if !slices.Contains(table, d) {
					t.Errorf("sessions is %q, want it to keep %q", table, d)
				}
			}
			if _, err := w.ExecContext(ctx, `INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at)
				VALUES ('h-4', $1, 'u-2', 'local', 1, 1, 2)`, rowsOf(t, db, `SELECT id FROM sessions WHERE token_hash = 'h-1'`)[0][0]); err == nil {
				t.Error("two sessions share an id")
			}
			// A user's deletion still takes their sessions with it.
			if _, err := w.ExecContext(ctx, `DELETE FROM users WHERE id = 'u-1'`); err != nil {
				t.Fatal(err)
			}
			if n := rowsOf(t, db, `SELECT count(*) FROM sessions`)[0][0]; n != "1" {
				t.Errorf("%s sessions left after deleting u-1, want 1", n)
			}
			if v := rowsOf(t, db, `SELECT version FROM tenantkit_schema_version WHERE stream = 'kit'`)[0][0]; v != "7" {
				t.Errorf("kit stream at version %s, want 7", v)
			}
		})
	}
}
