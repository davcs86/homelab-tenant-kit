package identity_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

var errHook = errors.New("the tenant's user-created hook refused")

// createdHook installs a user-created hook for the test that records each call, checks that the new user is already
// visible in the hook's transaction, and returns fail's error; it is removed when the test ends.
func createdHook(t *testing.T, fail error) *[]identity.CreatedUser {
	t.Helper()
	var calls []identity.CreatedUser
	identity.SetUserCreatedHook(func(ctx context.Context, tx *sql.Tx, u identity.CreatedUser) error {
		var username string
		if err := tx.QueryRowContext(ctx, `SELECT username FROM users WHERE id = $1`, u.ID).Scan(&username); err != nil {
			t.Errorf("the hook cannot read its user in its transaction: %v", err)
		}
		if username != u.Username {
			t.Errorf("the hook's user is %q, its transaction holds %q", u.Username, username)
		}
		calls = append(calls, u)
		return fail
	})
	t.Cleanup(func() { identity.SetUserCreatedHook(nil) })
	return &calls
}

// TestUserCreatedHookRunsOnEveryCreation (kit v1.4.2, owner decision 2026-12-16): the tenant's user-created hook runs
// once for each user the kit creates, inside the creating transaction, with the new user's id, folded username and the
// roles they hold at creation: CreateUserTx (and so local.Create, the admin CLI's create and the CreateUser RPC) and
// Admit's first-use provisioning. CreateExternal (the admin CLI's create-external and the CreateExternalUser RPC) runs
// it at the user's first sign-in instead (kit v1.5.2). A provisioned user's next sign-in and a role assigned later are
// not creations.
func TestUserCreatedHookRunsOnEveryCreation(t *testing.T) {
	db, _ := kittest.Open(t)
	ctx := context.Background()
	calls := createdHook(t, nil)

	var id string
	if err := inTx(t, db, func(tx *sql.Tx) (err error) {
		id, err = identity.CreateUserTx(ctx, tx, "Ana", "reader", "editor", "reader")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	pw, err := local.Create(ctx, db, "bo", strings.Repeat("p", 16), "reader")
	if err != nil {
		t.Fatal(err)
	}
	external, err := identity.CreateExternal(ctx, db, "cy", extIssuer, "sub-cy")
	if err != nil {
		t.Fatal(err)
	}
	provisioned, err := identity.Admit(ctx, db, identity.Admission{
		Result: identity.Result{Issuer: extIssuer, Subject: "sub-di", Username: "Di"}, Roles: []string{"reader"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []identity.CreatedUser{
		{ID: id, Username: "ana", Roles: []string{"editor", "reader"}},
		{ID: pw, Username: "bo", Roles: []string{"reader"}},
		{ID: provisioned.ID, Username: "di", Roles: []string{"reader"}},
	}
	if !slices.EqualFunc(*calls, want, sameCreated) {
		t.Fatalf("hook calls %+v, want %+v", *calls, want)
	}

	// The external user's first sign-in completes their creation; a provisioned user's next one, and a role assigned
	// later, are not creations.
	for _, sub := range []string{"sub-cy", "sub-di"} {
		if _, err := identity.Admit(ctx, db, identity.Admission{
			Result: identity.Result{Issuer: extIssuer, Subject: sub, Username: "x"}, Roles: []string{"editor"}, Record: true}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Writer().ExecContext(ctx, `INSERT INTO assignments (user_id, role) VALUES ($1, 'editor')`, pw); err != nil {
		t.Fatal(err)
	}
	want = append(want, identity.CreatedUser{ID: external, Username: "cy", Roles: []string{"editor"}})
	if !slices.EqualFunc(*calls, want, sameCreated) {
		t.Fatalf("hook calls after sign-ins of existing users %+v, want %+v", *calls, want)
	}
}

func sameCreated(a, b identity.CreatedUser) bool {
	return a.ID == b.ID && a.Username == b.Username && slices.Equal(a.Roles, b.Roles)
}

// pending reports whether userID's user-created hook is still owed.
func pending(t *testing.T, db *store.DB, userID string) bool {
	t.Helper()
	var p bool
	if err := db.Reader().QueryRowContext(context.Background(), `SELECT created_hook_pending FROM users WHERE id = $1`,
		userID).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

// TestUserCreatedHookRunsAtCreateExternalFirstSignIn (kit v1.5.2, owner decision 2026-12-17): CreateExternal does not
// run the hook but marks it pending; the first sign-in through the issuer that admits the user runs it once, in that
// sign-in's transaction, with the roles its groups give, and clears the mark. A hook error fails that sign-in and keeps
// the mark, so a later sign-in runs it. An MCP admission (no Record) and a refused sign-in do not run it.
func TestUserCreatedHookRunsAtCreateExternalFirstSignIn(t *testing.T) {
	db, _ := kittest.Open(t)
	ctx := context.Background()
	calls := createdHook(t, nil)
	admit := func(record bool, roles ...string) error {
		_, err := identity.Admit(ctx, db, identity.Admission{
			Result: identity.Result{Issuer: extIssuer, Subject: "sub-cy", Username: "cy"}, Roles: roles, Record: record})
		return err
	}

	id, err := identity.CreateExternal(ctx, db, "Cy", extIssuer, "sub-cy")
	if err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 || !pending(t, db, id) {
		t.Fatalf("after CreateExternal: hook calls %+v, pending %v; want none, pending", *calls, pending(t, db, id))
	}
	if err := admit(false, "reader"); err != nil {
		t.Fatal(err)
	}
	if err := admit(true); !errors.Is(err, identity.ErrNoRole) {
		t.Fatalf("a sign-in in no role group: %v", err)
	}
	if len(*calls) != 0 || !pending(t, db, id) {
		t.Fatalf("after an MCP admission and a refused sign-in: hook calls %+v, pending %v", *calls, pending(t, db, id))
	}

	identity.SetUserCreatedHook(func(ctx context.Context, tx *sql.Tx, u identity.CreatedUser) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO assignments (user_id, role) VALUES ($1, 'reader')`, u.ID); err != nil {
			t.Error(err)
		}
		return errHook
	})
	if err := admit(true, "editor"); !errors.Is(err, errHook) {
		t.Fatalf("a sign-in whose hook fails: %v", err)
	}
	var signedIn, roles int
	if err := db.Reader().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM users WHERE id = $1 AND signed_in_at IS NOT NULL),
		(SELECT count(*) FROM directory_roles WHERE user_id = $1) + (SELECT count(*) FROM assignments WHERE user_id = $1)`,
		id).Scan(&signedIn, &roles); err != nil {
		t.Fatal(err)
	}
	if !pending(t, db, id) || signedIn != 0 || roles != 0 {
		t.Fatalf("a failed hook left pending %v, a recorded sign-in %d, %d roles; want all rolled back", pending(t, db, id), signedIn, roles)
	}

	calls = createdHook(t, nil)
	for range 2 {
		if err := admit(true, "reader", "editor"); err != nil {
			t.Fatal(err)
		}
	}
	if want := []identity.CreatedUser{{ID: id, Username: "cy", Roles: []string{"editor", "reader"}}}; !slices.EqualFunc(*calls, want, sameCreated) {
		t.Fatalf("hook calls %+v, want %+v", *calls, want)
	}
	if pending(t, db, id) {
		t.Fatal("the hook is still pending after it ran")
	}
}

// TestPendingUserCreatedHookRunsOnceUnderRacingSignIns: first sign-ins racing for a CreateExternal user run the hook
// once between them.
func TestPendingUserCreatedHookRunsOnceUnderRacingSignIns(t *testing.T) {
	db, _ := kittest.Open(t)
	ctx := context.Background()
	var n atomic.Int32
	identity.SetUserCreatedHook(func(context.Context, *sql.Tx, identity.CreatedUser) error {
		n.Add(1)
		return nil
	})
	t.Cleanup(func() { identity.SetUserCreatedHook(nil) })
	if _, err := identity.CreateExternal(ctx, db, "cy", extIssuer, "sub-cy"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := identity.Admit(ctx, db, identity.Admission{Result: identity.Result{Issuer: extIssuer,
				Subject: "sub-cy", Username: "cy"}, Roles: []string{"reader"}, Record: true}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := n.Load(); got != 1 {
		t.Fatalf("racing first sign-ins ran the hook %d times, want 1", got)
	}
}

// TestUserCreatedHookErrorLeavesNoUser: an error from the hook fails each creation, wrapped so that errors.Is finds
// it, and leaves no user, identity or assignment behind.
func TestUserCreatedHookErrorLeavesNoUser(t *testing.T) {
	db, _ := kittest.Open(t)
	ctx := context.Background()
	calls := createdHook(t, errHook)

	if err := inTx(t, db, func(tx *sql.Tx) error {
		_, err := identity.CreateUserTx(ctx, tx, "ana", "reader")
		return err
	}); !errors.Is(err, errHook) {
		t.Errorf("CreateUserTx: err %v, want the hook's", err)
	}
	if _, err := local.Create(ctx, db, "bo", strings.Repeat("p", 16), "reader"); !errors.Is(err, errHook) {
		t.Errorf("local.Create: err %v, want the hook's", err)
	}
	if _, err := identity.Admit(ctx, db, identity.Admission{
		Result: identity.Result{Issuer: extIssuer, Subject: "sub-di", Username: "di"}, Roles: []string{"reader"}}); !errors.Is(err, errHook) {
		t.Errorf("Admit: err %v, want the hook's", err)
	}
	if len(*calls) != 3 {
		t.Errorf("%d hook calls, want 3", len(*calls))
	}
	for _, table := range []string{"users", "identities", "assignments"} {
		if n := count(t, db, table); n != 0 {
			t.Errorf("a refused creation left %d rows in %s", n, table)
		}
	}
}
