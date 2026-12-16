package acl_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/migrate/kit"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// exec runs q on db's writer.
func exec(t *testing.T, db *store.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Writer().ExecContext(context.Background(), q, args...); err != nil {
		t.Fatal(err)
	}
}

// directoryUser is a user whose only identity is a single sign-on one, holding roles from the directory.
func directoryUser(t *testing.T, db *store.DB, username string, roles ...string) string {
	t.Helper()
	id := newUser(t, db, username)
	exec(t, db, `DELETE FROM identities WHERE user_id = $1`, id)
	exec(t, db, `INSERT INTO identities (user_id, issuer, subject) VALUES ($1, 'https://sso.example.test', $2)`, id, "s-"+username)
	for _, r := range roles {
		exec(t, db, `INSERT INTO directory_roles (user_id, role) VALUES ($1, $2)`, id, r)
	}
	return id
}

// assigned is a local user holding roles by assignment, written directly, whatever the rules say.
func assigned(t *testing.T, db *store.DB, username string, roles ...string) string {
	t.Helper()
	id := newUser(t, db, username)
	for _, r := range roles {
		exec(t, db, `INSERT INTO assignments (user_id, role) VALUES ($1, $2)`, id, r)
	}
	return id
}

// inTx runs f in a write transaction of db and commits it when commit is set, else rolls it back.
func inTx(t *testing.T, db *store.DB, commit bool, f func(tx *sql.Tx) error) error {
	t.Helper()
	tx, err := db.Writer().BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = f(tx)
	if err != nil || !commit {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// TestGrantTxRefusesANonHolderOrConflictedTarget is the store's row (spec 2026-12-09 §6.9): GrantTx gives a grant-only
// role only to a user holding one of its holder roles without a conflict, and refuses every other target with
// acl.ErrNoTarget, the very error an unknown user gets; a refusal writes nothing.
func TestGrantTxRefusesANonHolderOrConflictedTarget(t *testing.T) {
	db, rs := familyDB(t)
	ctx := context.Background()
	pam := assigned(t, db, "pam", "parent")
	sam := directoryUser(t, db, "sam", "parent")
	for name, target := range map[string]string{
		"an unknown user":                      "no-such-user",
		"a user holding no role":               assigned(t, db, "nora"),
		"a user holding no holder role":        assigned(t, db, "vic", "viewer"),
		"an admin":                             assigned(t, db, "abe", "admin"),
		"a holder in an exclusive pair":        assigned(t, db, "bo", "admin", "parent"),
		"a directory holder in a pair":         directoryUser(t, db, "di", "admin", "parent"),
		"a holder holding the role by mistake": assigned(t, db, "gus", "guardian"),
	} {
		err := inTx(t, db, true, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, target, "report", "r1", "guardian") })
		if err != acl.ErrNoTarget {
			t.Errorf("%s: %v, want acl.ErrNoTarget itself", name, err)
		}
	}
	// A role that can never hold grants (admin) may not receive any grant, a role that is not grant-only included.
	abe := rows(t, db, `SELECT id FROM users WHERE username = 'abe'`)[0]
	if err := inTx(t, db, true, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, abe, "report", "r1", "viewer") }); err != acl.ErrNoTarget {
		t.Fatalf("a viewer grant to an admin: %v, want acl.ErrNoTarget", err)
	}
	if got := rows(t, db, `SELECT user_id FROM grants`); len(got) != 0 {
		t.Fatalf("refused grants wrote %v", got)
	}

	for _, holder := range []string{pam, sam} {
		ok(t, inTx(t, db, true, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, holder, "report", "r1", "guardian") }))
		// Holding it already is not an error.
		ok(t, inTx(t, db, true, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, holder, "report", "r1", "guardian") }))
	}
	// A role that is not grant-only goes to anyone without a conflict.
	vic := rows(t, db, `SELECT id FROM users WHERE username = 'vic'`)[0]
	ok(t, inTx(t, db, true, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, vic, "report", "r2", "viewer") }))
	if err := inTx(t, db, true, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, pam, "report", "r1", "nope") }); !errors.Is(err, acl.ErrUnknownRole) {
		t.Fatalf("unknown role: %v", err)
	}
	want := []string{pam + " r1 guardian", sam + " r1 guardian", vic + " r2 viewer"}
	slices.Sort(want)
	if got := rows(t, db, `SELECT user_id || ' ' || resource_id || ' ' || role FROM grants ORDER BY 1`); !slices.Equal(got, want) {
		t.Fatalf("grants %v, want %v", got, want)
	}
	// Without rules, as acl.Grant applies them, only an unknown user is refused.
	nora := rows(t, db, `SELECT id FROM users WHERE username = 'nora'`)[0]
	ok(t, inTx(t, db, false, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, acl.RoleSet{}, nora, "report", "r1", "guardian") }))
	if err := acl.Grant(ctx, db, "no-such-user", "report", "r1", "viewer"); err != acl.ErrNoTarget {
		t.Fatalf("acl.Grant to an unknown user: %v, want acl.ErrNoTarget", err)
	}
}

// TestGrantTxAndUngrantTxFollowTheirTransaction: a grant or an ungrant made in a transaction the caller then rolls back
// leaves nothing; committed, it stands.
func TestGrantTxAndUngrantTxFollowTheirTransaction(t *testing.T) {
	db, rs := familyDB(t)
	ctx := context.Background()
	pam := assigned(t, db, "pam", "parent")
	grant := func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, pam, "report", "r1", "guardian") }
	ungrant := func(tx *sql.Tx) error { return acl.UngrantTx(ctx, tx, pam, "report", "r1", "guardian") }
	ok(t, inTx(t, db, false, grant))
	if n := len(rows(t, db, `SELECT user_id FROM grants`)); n != 0 {
		t.Fatalf("a rolled-back GrantTx left %d grants", n)
	}
	ok(t, inTx(t, db, true, grant))
	ok(t, inTx(t, db, false, ungrant))
	if n := len(rows(t, db, `SELECT user_id FROM grants`)); n != 1 {
		t.Fatalf("a rolled-back UngrantTx left %d grants, want 1", n)
	}
	ok(t, inTx(t, db, true, ungrant))
	ok(t, inTx(t, db, true, ungrant)) // removing a grant that does not exist is not an error
	if n := len(rows(t, db, `SELECT user_id FROM grants`)); n != 0 {
		t.Fatalf("a committed UngrantTx left %d grants", n)
	}
}

// TestActiveHolders: of the users holding a grant, ActiveHolders keeps the enabled ones holding a holder role without a
// conflict and, with a single sign-on identity, within decision 20's 24-hour bound of their last successful check, else
// their last sign-in, else the import (spec 2026-12-09 §6.9, decision 20).
func TestActiveHolders(t *testing.T) {
	db, rs := familyDB(t)
	ctx := context.Background()
	now := time.Unix(1_800_000_000, 0)
	hours := func(h int) int64 { return now.Add(-time.Duration(h) * time.Hour).Unix() }
	grant := func(id string) { ok(t, acl.Grant(ctx, db, id, "report", "r1", "guardian")) }

	want := map[string]bool{}
	pam := assigned(t, db, "pam", "parent") // a local holder: no bound
	grant(pam)
	want[pam] = true
	dee := assigned(t, db, "dee", "parent") // disabled
	grant(dee)
	exec(t, db, `UPDATE users SET disabled = TRUE WHERE id = $1`, dee)
	bo := assigned(t, db, "bo", "parent") // holds both of an exclusive pair
	grant(bo)
	exec(t, db, `INSERT INTO assignments (user_id, role) VALUES ($1, 'admin')`, bo)
	vic := assigned(t, db, "vic", "viewer") // holds no holder role
	grant(vic)
	sam := directoryUser(t, db, "sam", "parent") // signed in an hour ago
	grant(sam)
	exec(t, db, `UPDATE users SET signed_in_at = $1 WHERE id = $2`, hours(1), sam)
	want[sam] = true
	cy := directoryUser(t, db, "cy", "parent") // checked an hour ago, signed in long before
	grant(cy)
	exec(t, db, `UPDATE users SET checked_at = $1, signed_in_at = $2 WHERE id = $3`, hours(1), hours(72), cy)
	want[cy] = true
	old := directoryUser(t, db, "old", "parent") // last checked 25 hours ago, signed in more recently than that
	grant(old)
	exec(t, db, `UPDATE users SET checked_at = $1, signed_in_at = $2 WHERE id = $3`, hours(25), hours(2), old)
	gone := directoryUser(t, db, "gone", "parent") // signed in 25 hours ago, never checked
	grant(gone)
	exec(t, db, `UPDATE users SET signed_in_at = $1 WHERE id = $2`, hours(25), gone)
	never := directoryUser(t, db, "never", "parent") // neither checked nor signed in, and no import
	grant(never)
	di := directoryUser(t, db, "di", "admin", "parent") // the directory gives both of a pair
	grant(di)
	exec(t, db, `UPDATE users SET signed_in_at = $1 WHERE id = $2`, hours(1), di)
	// Another role and another resource are not counted.
	ok(t, acl.Grant(ctx, db, pam, "report", "r2", "guardian"))
	kim := assigned(t, db, "kim", "parent")
	ok(t, acl.Grant(ctx, db, kim, "report", "r1", "caregiver"))

	active := func() []string {
		t.Helper()
		var got []string
		ok(t, inTx(t, db, false, func(tx *sql.Tx) (err error) {
			got, err = acl.ActiveHolders(ctx, tx, rs, "report", "r1", "guardian", now)
			return err
		}))
		return got
	}
	check := func() {
		t.Helper()
		var w []string
		for id := range want {
			w = append(w, id)
		}
		slices.Sort(w)
		if got := active(); !slices.Equal(got, w) {
			t.Fatalf("ActiveHolders = %v, want %v (pam %s, sam %s, cy %s, never %s)", got, w, pam, sam, cy, never)
		}
	}
	check()

	// Without rules every enabled holder within the bound counts.
	var plain []string
	ok(t, inTx(t, db, false, func(tx *sql.Tx) (err error) {
		plain, err = acl.ActiveHolders(ctx, tx, acl.RoleSet{}, "report", "r1", "guardian", now)
		return err
	}))
	if wantPlain := sorted(pam, bo, vic, sam, cy, di); !slices.Equal(plain, wantPlain) {
		t.Fatalf("without rules ActiveHolders = %v, want %v", plain, wantPlain)
	}

	// An import an hour ago starts the bound for someone neither checked nor signed in since, as the refresh counts it.
	if kittest.Driver() == "sqlite" {
		exec(t, db, `CREATE TABLE tenantkit_import (imported_at INTEGER NOT NULL)`)
		exec(t, db, `INSERT INTO tenantkit_import (imported_at) VALUES ($1)`, hours(1))
		want[never] = true
		check()
	}
}

func sorted(ids ...string) []string {
	return slices.Sorted(slices.Values(ids))
}

// TestGrantTxOneRolePerResource: with acl.one_role_per_resource's stream applied, GrantTx refuses a second role on one
// resource with acl.ErrOneRolePerResource, writing nothing; the same grant again, and the role on another resource, are
// allowed.
func TestGrantTxOneRolePerResource(t *testing.T) {
	db, rs := familyDB(t)
	ctx := context.Background()
	s, err := kit.OneRolePerResource(db.Dialect())
	ok(t, err)
	ok(t, migrate.Run(ctx, db, s))
	pam := assigned(t, db, "pam", "parent")
	grant := func(id, role string) error {
		return inTx(t, db, true, func(tx *sql.Tx) error { return acl.GrantTx(ctx, tx, rs, pam, "report", id, role) })
	}
	ok(t, grant("r1", "guardian"))
	ok(t, grant("r1", "guardian"))
	ok(t, grant("r2", "caregiver"))
	if err := grant("r1", "caregiver"); err != acl.ErrOneRolePerResource {
		t.Fatalf("a second role on r1: %v, want acl.ErrOneRolePerResource", err)
	}
	if got := rows(t, db, `SELECT resource_id || ' ' || role FROM grants ORDER BY 1`); !slices.Equal(got, []string{"r1 guardian", "r2 caregiver"}) {
		t.Fatalf("grants %v", got)
	}
}
