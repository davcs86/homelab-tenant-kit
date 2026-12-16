package ldap_test

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/directory"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// TestPlatformRefreshSeesARemoval runs one role-refresh pass (spec 2026-12-09 decision 20, §6.8) against the platform's
// pinned directory image, which scripts/ldap-integration-test.sh starts and fills: ana in ref, ref-editor and
// sso_people with an sso-sub; bob in ref with an sso-sub, out of sso_people and of every role group. Both signed in as
// editors; a third person, once resolved, is gone from the directory. One pass keeps ana's roles and stores her entry,
// and revokes bob and the person gone, recording their cleanups; for a tenant whose group the directory does not hold,
// the probe fails and the absence revokes no one. No log line names a person.
func TestPlatformRefreshSeesARemoval(t *testing.T) {
	dir := os.Getenv("TENANTKIT_TEST_LDAP")
	if dir == "" {
		t.Skip("TENANTKIT_TEST_LDAP is unset: scripts/ldap-integration-test.sh runs this against the platform's directory")
	}
	env := pairs(t, filepath.Join(dir, "directory.env"))
	people := pairs(t, filepath.Join(dir, "people"))
	settings := ldap.Settings{URL: env["LDAP_URL"], BaseDN: env["LDAP_BASE_DN"], BindDN: env["LDAP_BIND_DN"],
		BindPassword: env["LDAP_BIND_PASSWORD"], CAFile: env["LDAP_CA_FILE"]}
	roles := kittest.Roles(t, kittest.RolesYAML)
	ctx := context.Background()
	const issuer = "https://sso.example.test"

	for _, c := range []struct {
		tenant string
		revoke bool
	}{{"ref", true}, {"nogroup", false}} {
		t.Run(c.tenant, func(t *testing.T) {
			d, err := ldap.NewDirectory(settings, c.tenant, roles)
			if err != nil {
				t.Fatal(err)
			}
			db := storetest.Open(t, "sqlite")
			kittest.Migrate(t, db, roles)
			add := func(name, subject string) string {
				id, err := identity.CreateExternal(ctx, db, name, issuer, subject)
				if err != nil {
					t.Fatal(err)
				}
				write(t, db, func(tx *sql.Tx) error { return acl.SetDirectoryRoles(ctx, tx, id, []string{"editor"}) })
				exec(t, db, `UPDATE users SET signed_in_at = $1 WHERE id = $2`, time.Now().Add(-time.Hour).Unix(), id)
				exec(t, db, `INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at) VALUES ($1, $1, $2, 'oidc', 0, 0, $3)`,
					"h-"+id, id, time.Now().Add(time.Hour).Unix())
				return id
			}
			ana := add("ana", people["ana."+ldap.SubAttribute])
			bob := add("bob", people["bob."+ldap.SubAttribute])
			gone := add("gone", "not-a-subject")
			exec(t, db, `UPDATE identities SET entry_uuid = 'not-an-entry-uuid', directory_user_id = 'nobody' WHERE user_id = $1`, gone)
			var log bytes.Buffer
			r := &directory.Refresher{DB: db, Directory: d, Now: time.Now, Log: slog.New(slog.NewJSONHandler(&log, nil)),
				CacheTTL: 2 * time.Minute, Bound: 24 * time.Hour}
			if err := r.Pass(ctx); err != nil {
				t.Fatal(err)
			}
			state := func(id string) (roles []string, sessions, cleanups int) {
				roles, err := acl.UserRoles(ctx, db, id)
				if err != nil {
					t.Fatal(err)
				}
				return roles, count(t, db, `SELECT count(*) FROM sessions WHERE user_id = $1`, id),
					count(t, db, `SELECT count(*) FROM tenantkit_role_cleanup WHERE user_id = $1`, id)
			}
			switch roles, sessions, cleanups := state(bob); {
			case c.revoke && (len(roles) != 0 || sessions != 0 || cleanups != 1):
				t.Fatalf("bob, out of sso_people and every role group: roles %v, %d sessions, %d cleanups", roles, sessions, cleanups)
			case !c.revoke && (len(roles) != 0 || sessions != 0):
				// bob's entry answers whatever the probe says: out of this tenant's group too.
				t.Fatalf("bob for a tenant without its group: roles %v, %d sessions", roles, sessions)
			}
			roles, sessions, cleanups := state(gone)
			if c.revoke != (len(roles) == 0 && sessions == 0 && cleanups == 1) {
				t.Fatalf("the person gone (revoke %t): roles %v, %d sessions, %d cleanups", c.revoke, roles, sessions, cleanups)
			}
			if c.revoke {
				roles, sessions, cleanups := state(ana)
				if !slices.Equal(roles, []string{"editor"}) || sessions != 1 || cleanups != 0 {
					t.Fatalf("ana, unchanged: roles %v, %d sessions, %d cleanups", roles, sessions, cleanups)
				}
				if n := count(t, db, `SELECT count(*) FROM identities WHERE user_id = $1 AND entry_uuid IS NOT NULL
					AND directory_user_id = 'ana'`, ana); n != 1 {
					t.Fatal("ana's resolved entry and user id were not stored")
				}
			}
			for _, s := range []string{people["ana."+ldap.SubAttribute], people["bob."+ldap.SubAttribute], `"ana"`, `"bob"`,
				"dc=", ana, bob, gone} {
				if strings.Contains(log.String(), s) {
					t.Fatal("a log line names a person or an entry")
				}
			}
		})
	}
}

// pairs reads KEY=value lines.
func pairs(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]string{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		if k, v, ok := strings.Cut(s.Text(), "="); ok {
			out[k] = v
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func exec(t *testing.T, db *store.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Writer().Exec(q, args...); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, db *store.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.Reader().QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func write(t *testing.T, db *store.DB, f func(*sql.Tx) error) {
	t.Helper()
	tx, err := db.Writer().Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
