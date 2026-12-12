package importer_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/importer"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// testIssuer is a made-up provider, as the API's OIDC_ISSUER names it.
const testIssuer = "https://sso.example.test"

// A kit argon2id PHC string (m=19456, t=2, p=1): synthetic salt and key, never a real password's.
const (
	kitHash   = "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U"
	otherHash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0c2FsdA$a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U"
)

// rolesDB is a migrated kit database whose roles table holds admin and viewer, as roles.yaml's migration writes them.
func rolesDB(t *testing.T) *store.DB {
	t.Helper()
	f := newFixture(t, -1)
	if _, err := f.db.Writer().Exec(`INSERT INTO roles (name) VALUES ('admin'), ('viewer')`); err != nil {
		t.Fatal(err)
	}
	return f.db
}

// inTx runs work in a write transaction that is rolled back, so each case starts from the same database.
func inTx(t *testing.T, db *store.DB, work func(tx *sql.Tx)) {
	t.Helper()
	tx, err := db.Writer().BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	work(tx)
}

// legacyUsers are synthetic: an administrator with a password and single sign-on, one with single sign-on only, a
// disabled single sign-on user, a disabled local-only user, and a name the kit refuses (a leading dot) that collides,
// once stripped, with another's.
func legacyUsers() []importer.ImportedUser {
	return []importer.ImportedUser{
		{ID: "0b5c3e9a-1111-4aaa-8bbb-000000000001", Username: "ana", CreatedAt: 1700000000, PasswordHash: kitHash,
			External: []importer.ExternalIdentity{{Issuer: testIssuer, Subject: "sub-ana"}}, Role: "admin"},
		{ID: "0b5c3e9a-2222-4aaa-8bbb-000000000002", Username: "bo", CreatedAt: 1700000100,
			External: []importer.ExternalIdentity{{Issuer: testIssuer, Subject: "sub-bo"}}, Role: "admin"},
		{ID: "0b5c3e9a-3333-4aaa-8bbb-000000000003", Username: "cy", Disabled: true, CreatedAt: 1700000200,
			External: []importer.ExternalIdentity{{Issuer: testIssuer, Subject: "sub-cy"}}, Role: "admin"},
		{ID: "0b5c3e9a-4444-4aaa-8bbb-000000000004", Username: "di", Disabled: true, CreatedAt: 1700000300,
			PasswordHash: kitHash, Role: "admin"},
		{ID: "ab12cd34-5555-4aaa-8bbb-000000000005", Username: ".ana", CreatedAt: 1700000400, PasswordHash: kitHash,
			Role: "viewer"},
	}
}

var userOpts = importer.UserOptions{OIDCIssuer: testIssuer}

// TestImportUsersCarriesUpdatedAt: a legacy user's UpdatedAt becomes the kit's updated_at, and a zero UpdatedAt (a
// source with no such column) takes CreatedAt (Phase 5b OQ-7).
func TestImportUsersCarriesUpdatedAt(t *testing.T) {
	ctx := context.Background()
	db := rolesDB(t)
	inTx(t, db, func(tx *sql.Tx) {
		users := legacyUsers()
		users[0].UpdatedAt = 1700000050
		if _, err := importer.ImportUsers(ctx, tx, users, userOpts); err != nil {
			t.Fatal(err)
		}
		got := query(t, tx, `SELECT id || ' ' || CAST(updated_at AS TEXT) FROM users ORDER BY id`)
		want := []string{
			"0b5c3e9a-1111-4aaa-8bbb-000000000001 1700000050",
			"0b5c3e9a-2222-4aaa-8bbb-000000000002 1700000100",
			"0b5c3e9a-3333-4aaa-8bbb-000000000003 1700000200",
			"0b5c3e9a-4444-4aaa-8bbb-000000000004 1700000300",
			"ab12cd34-5555-4aaa-8bbb-000000000005 1700000400",
		}
		if !slices.Equal(got, want) {
			t.Errorf("updated_at %q, want %q", got, want)
		}
		if _, problems, err := importer.CheckUsers(ctx, tx, users, userOpts); err != nil || len(problems) > 0 {
			t.Errorf("CheckUsers after the import: %v, %v", problems, err)
		}
	})
}

func TestRenameRule(t *testing.T) {
	const id = "AB-12cd_34ef-5678-90"
	taken := func(names ...string) func(string) bool {
		return func(n string) bool {
			return slices.ContainsFunc(names, func(t string) bool { return strings.EqualFold(t, n) })
		}
	}
	for _, c := range []struct {
		name, id string
		taken    []string
		want     string
		ok       bool
	}{
		{"ana", id, nil, "ana", true},
		{".ana", id, nil, "ana", true},
		{"_ana", id, nil, "ana", true},
		{"-ana", id, nil, "ana", true},
		{"._-ana", id, nil, "ana", true},
		// A collision, whatever the case, takes the first 6 of the id's [a-z0-9]: 12cd34 (the id's capitals are not).
		{".ana", id, []string{"ANA"}, "ana-12cd34", true},
		{".ana", id, []string{"ana", "Ana-12CD34"}, "ana-12cd34ef", true},
		{".ana", id, []string{"ana", "ana-12cd34", "ana-12cd34ef"}, "", false},
		{"...", id, nil, "", false},
		{"", id, nil, "", false},
		// The kit's username pattern still applies: capitals and other characters are not renamed away.
		{"Ana", id, nil, "", false},
		{".a b", id, nil, "", false},
		// Too short an id for a suffix.
		{".ana", "x-1", []string{"ana"}, "", false},
		// A suffix that would pass 64 characters.
		{"." + strings.Repeat("a", 63), id, []string{strings.Repeat("a", 63)}, "", false},
	} {
		got, ok := importer.RenameUsername(c.name, c.id, taken(c.taken...))
		if got != c.want || ok != c.ok {
			t.Errorf("RenameUsername(%q, %q, taken %v) = %q, %t; want %q, %t", c.name, c.id, c.taken, got, ok, c.want, c.ok)
		}
	}
}

func TestImportUsersKeepsIDsHashesSubjects(t *testing.T) {
	db := rolesDB(t)
	ctx := context.Background()
	inTx(t, db, func(tx *sql.Tx) {
		renames, err := importer.ImportUsers(ctx, tx, legacyUsers(), userOpts)
		if err != nil {
			t.Fatal(err)
		}
		// ana keeps her name; .ana, stripped, collides with it and takes the id's first 6 [a-z0-9].
		if want := (importer.Renames{{ID: "ab12cd34-5555-4aaa-8bbb-000000000005", From: ".ana", To: "ana-ab12cd"}}); !slices.Equal(renames, want) {
			t.Fatalf("renames %v, want %v", renames, want)
		}
		users := query(t, tx, `SELECT id || ' ' || username || ' ' || disabled || ' ' || created_at FROM users ORDER BY id`)
		want := []string{
			"0b5c3e9a-1111-4aaa-8bbb-000000000001 ana 0 1700000000",
			"0b5c3e9a-2222-4aaa-8bbb-000000000002 bo 0 1700000100",
			"0b5c3e9a-3333-4aaa-8bbb-000000000003 cy 1 1700000200",
			"0b5c3e9a-4444-4aaa-8bbb-000000000004 di 1 1700000300",
			"ab12cd34-5555-4aaa-8bbb-000000000005 ana-ab12cd 0 1700000400",
		}
		if !slices.Equal(users, want) {
			t.Fatalf("users\n%v\nwant\n%v", users, want)
		}
		ids := query(t, tx, `SELECT user_id || ' ' || issuer || ' ' || subject || ' ' || COALESCE(secret_hash, '-') FROM identities ORDER BY user_id, issuer`)
		want = []string{
			"0b5c3e9a-1111-4aaa-8bbb-000000000001 " + testIssuer + " sub-ana -",
			"0b5c3e9a-1111-4aaa-8bbb-000000000001 local 0b5c3e9a-1111-4aaa-8bbb-000000000001 " + kitHash,
			"0b5c3e9a-2222-4aaa-8bbb-000000000002 " + testIssuer + " sub-bo -",
			"0b5c3e9a-3333-4aaa-8bbb-000000000003 " + testIssuer + " sub-cy -",
			"0b5c3e9a-4444-4aaa-8bbb-000000000004 local 0b5c3e9a-4444-4aaa-8bbb-000000000004 " + kitHash,
			"ab12cd34-5555-4aaa-8bbb-000000000005 local ab12cd34-5555-4aaa-8bbb-000000000005 " + kitHash,
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("identities\n%v\nwant\n%v", ids, want)
		}
	})

	// An unknown role refuses, writing nothing.
	inTx(t, db, func(tx *sql.Tx) {
		users := legacyUsers()
		users[1].Role = "owner"
		if _, err := importer.ImportUsers(ctx, tx, users, userOpts); !errors.Is(err, acl.ErrUnknownRole) {
			t.Fatalf("an unknown role: err %v, want acl.ErrUnknownRole", err)
		}
	})
	// A name the rule cannot resolve refuses, naming no one.
	inTx(t, db, func(tx *sql.Tx) {
		users := legacyUsers()
		users[1].Username = "..."
		_, err := importer.ImportUsers(ctx, tx, users, userOpts)
		if err == nil || strings.Contains(err.Error(), users[1].ID) {
			t.Fatalf("an unresolvable name: err %v, want a refusal that names no user", err)
		}
	})
}

func TestImportSeedsRolesAsImplied(t *testing.T) {
	db := rolesDB(t)
	inTx(t, db, func(tx *sql.Tx) {
		if _, err := importer.ImportUsers(context.Background(), tx, legacyUsers(), userOpts); err != nil {
			t.Fatal(err)
		}
		// Enabled with an identity: directory_roles. Disabled with one: none (resolved before re-enabling). Without
		// one: assignments, disabled or not (OQ-19).
		if got, want := query(t, tx, `SELECT user_id || ' ' || role FROM directory_roles ORDER BY user_id`), []string{
			"0b5c3e9a-1111-4aaa-8bbb-000000000001 admin",
			"0b5c3e9a-2222-4aaa-8bbb-000000000002 admin",
		}; !slices.Equal(got, want) {
			t.Errorf("directory_roles %v, want %v", got, want)
		}
		if got, want := query(t, tx, `SELECT user_id || ' ' || role FROM assignments ORDER BY user_id`), []string{
			"0b5c3e9a-4444-4aaa-8bbb-000000000004 admin",
			"ab12cd34-5555-4aaa-8bbb-000000000005 viewer",
		}; !slices.Equal(got, want) {
			t.Errorf("assignments %v, want %v", got, want)
		}
	})
}

func TestImportGrants(t *testing.T) {
	db := rolesDB(t)
	ctx := context.Background()
	inTx(t, db, func(tx *sql.Tx) {
		if _, err := importer.ImportUsers(ctx, tx, legacyUsers(), userOpts); err != nil {
			t.Fatal(err)
		}
		grants := []importer.ImportedGrant{
			{UserID: "0b5c3e9a-2222-4aaa-8bbb-000000000002", ResourceType: "kid", ResourceID: "k-1", Role: "viewer"},
			{UserID: "0b5c3e9a-1111-4aaa-8bbb-000000000001", ResourceType: "kid", ResourceID: "k-1", Role: "admin"},
		}
		if err := importer.ImportGrants(ctx, tx, grants); err != nil {
			t.Fatal(err)
		}
		counts, problems, err := importer.CheckGrants(ctx, tx, grants)
		if err != nil || len(problems) > 0 || counts["grants"] != 2 {
			t.Fatalf("CheckGrants: counts %v, problems %v, err %v", counts, problems, err)
		}
		if _, err := tx.Exec(`UPDATE grants SET resource_id = 'k-2' WHERE role = 'viewer'`); err != nil {
			t.Fatal(err)
		}
		if _, problems, _ := importer.CheckGrants(ctx, tx, grants); len(problems) == 0 {
			t.Fatal("CheckGrants missed a changed grant")
		}
		if err := importer.ImportGrants(ctx, tx, []importer.ImportedGrant{{UserID: grants[0].UserID, ResourceType: "kid",
			ResourceID: "k-9", Role: "owner"}}); !errors.Is(err, acl.ErrUnknownRole) {
			t.Fatalf("an unknown role: err %v, want acl.ErrUnknownRole", err)
		}
	})
}

func TestCheckUsersCatchesEachTamper(t *testing.T) {
	ctx := context.Background()
	const ana, bo, di, dot = "0b5c3e9a-1111-4aaa-8bbb-000000000001", "0b5c3e9a-2222-4aaa-8bbb-000000000002",
		"0b5c3e9a-4444-4aaa-8bbb-000000000004", "ab12cd34-5555-4aaa-8bbb-000000000005"
	for _, c := range []struct {
		name   string
		tamper string // run after the import, in its transaction
		source func([]importer.ImportedUser)
		code   string
		id     string
	}{
		{name: "username", tamper: `UPDATE users SET username = 'bob' WHERE id = '` + bo + `'`, code: "user", id: bo},
		{name: "a rename", tamper: `UPDATE users SET username = 'ana-other' WHERE id = '` + dot + `'`, code: "rename", id: dot},
		{name: "disabled", tamper: `UPDATE users SET disabled = 1 WHERE id = '` + bo + `'`, code: "user", id: bo},
		{name: "created_at", tamper: `UPDATE users SET created_at = 1 WHERE id = '` + bo + `'`, code: "user", id: bo},
		{name: "updated_at", tamper: `UPDATE users SET updated_at = 1 WHERE id = '` + bo + `'`, code: "user", id: bo},
		{name: "a missing user", tamper: `DELETE FROM users WHERE id = '` + di + `'`, code: "user", id: di},
		{name: "a hash", tamper: `UPDATE identities SET secret_hash = '` + otherHash + `' WHERE user_id = '` + ana + `' AND issuer = 'local'`, code: "identity", id: ana},
		{name: "a subject", tamper: `UPDATE identities SET subject = 'sub-x' WHERE user_id = '` + bo + `'`, code: "identity", id: bo},
		{name: "an issuer", tamper: `UPDATE identities SET issuer = 'https://other.example.test' WHERE user_id = '` + bo + `'`, code: "identity", id: bo},
		{name: "an extra identity", tamper: `INSERT INTO identities (user_id, issuer, subject) VALUES ('` + di + `', 'ldap', 'x')`, code: "identity", id: di},
		{name: "a directory role", tamper: `DELETE FROM directory_roles WHERE user_id = '` + bo + `'`, code: "roles", id: bo},
		{name: "an assignment", tamper: `INSERT INTO assignments (user_id, role) VALUES ('` + bo + `', 'viewer')`, code: "roles", id: bo},
		{name: "an extra user", tamper: `INSERT INTO users (id, username, created_at) VALUES ('extra', 'extra', 1)`, code: "user", id: "extra"},
		{name: "a hash not the kit's", source: func(u []importer.ImportedUser) { u[0].PasswordHash = otherHash }, code: "hash", id: ana},
		{name: "a hash not argon2id", source: func(u []importer.ImportedUser) { u[0].PasswordHash = "$2y$10$abcdefghijklmnopqrstuv" }, code: "hash", id: ana},
	} {
		t.Run(c.name, func(t *testing.T) {
			db := rolesDB(t)
			inTx(t, db, func(tx *sql.Tx) {
				users := legacyUsers()
				if c.source != nil {
					c.source(users)
				}
				if _, err := importer.ImportUsers(ctx, tx, users, userOpts); err != nil {
					t.Fatal(err)
				}
				if counts, problems, err := importer.CheckUsers(ctx, tx, users, userOpts); c.source == nil && (err != nil || len(problems) > 0) {
					t.Fatalf("before the tamper: counts %v, problems %v, err %v", counts, problems, err)
				}
				if c.tamper != "" {
					if _, err := tx.Exec(c.tamper); err != nil {
						t.Fatal(err)
					}
				}
				_, problems, err := importer.CheckUsers(ctx, tx, users, userOpts)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(problems, importer.Problem{Code: c.code, ID: c.id}) {
					t.Fatalf("problems %v, want %s %s", problems, c.code, c.id)
				}
			})
		})
	}

	// Through Run: a problem rolls the import back, so there is no marker and no row.
	f := newFixture(t, 0)
	if _, err := f.db.Writer().Exec(`INSERT INTO roles (name) VALUES ('admin'), ('viewer')`); err != nil {
		t.Fatal(err)
	}
	users := legacyUsers()
	users[0].PasswordHash = otherHash
	out, err := f.run(t, userSource{users: users})
	refusedWith(t, err, importer.CodeCheckFailed)
	if !slices.Contains(out.Problems, importer.Problem{Code: "hash", ID: users[0].ID}) {
		t.Fatalf("problems %v, want the hash", out.Problems)
	}
	if f.marker(t) {
		t.Fatal("a refused import wrote the marker")
	}
	var n int
	if err := f.db.Reader().QueryRow(`SELECT (SELECT count(*) FROM users) + (SELECT count(*) FROM identities) +
		(SELECT count(*) FROM directory_roles) + (SELECT count(*) FROM assignments)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows after a refused import: %d, err %v", n, err)
	}
	if strings.Contains(f.log.String(), users[0].ID) || strings.Contains(f.log.String(), "ana") {
		t.Fatalf("the log names a user: %s", f.log.String())
	}
}

func TestIssuerMustEqualOIDCIssuer(t *testing.T) {
	db := rolesDB(t)
	ctx := context.Background()
	for name, issuer := range map[string]string{
		"another provider":   "https://other.example.test",
		"a trailing slash":   testIssuer + "/",
		"a different case":   strings.ToUpper(testIssuer),
		"no OIDC_ISSUER set": "",
	} {
		t.Run(name, func(t *testing.T) {
			inTx(t, db, func(tx *sql.Tx) {
				users := legacyUsers()
				opts := userOpts
				if issuer == "" {
					opts.OIDCIssuer = ""
				} else {
					users[1].External[0].Issuer = issuer
				}
				if _, err := importer.ImportUsers(ctx, tx, users, opts); err != nil {
					t.Fatal(err)
				}
				_, problems, err := importer.CheckUsers(ctx, tx, users, opts)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Contains(problems, importer.Problem{Code: "issuer", ID: users[1].ID}) {
					t.Fatalf("problems %v, want issuer %s", problems, users[1].ID)
				}
			})
		})
	}
}

// query returns each row's one text column.
func query(t *testing.T, tx *sql.Tx, q string) []string {
	t.Helper()
	rows, err := tx.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// userSource imports fixed users with the helpers, as a tenant's importer does; the legacy file only identifies it.
type userSource struct {
	users []importer.ImportedUser
}

func (userSource) Identify(ctx context.Context, src *sql.DB) (importer.SourceID, error) {
	return noteSource{}.Identify(ctx, src)
}

func (userSource) PreFlight(context.Context, *sql.DB) ([]importer.Problem, error) { return nil, nil }

func (s userSource) Users(context.Context, *sql.DB) ([]importer.ImportedUser, error) {
	return s.users, nil
}

func (s userSource) Import(ctx context.Context, tx *sql.Tx, _ *sql.DB) error {
	_, err := importer.ImportUsers(ctx, tx, s.users, userOpts)
	return err
}

func (s userSource) Check(ctx context.Context, tx *sql.Tx, _ *sql.DB) (importer.Counts, []importer.Problem, error) {
	return importer.CheckUsers(ctx, tx, s.users, userOpts)
}
