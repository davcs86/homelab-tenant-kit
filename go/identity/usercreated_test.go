package identity_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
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
// roles they hold at creation: CreateUserTx (and so local.Create, the admin CLI's create and the CreateUser RPC),
// CreateExternal (the admin CLI's create-external and the CreateExternalUser RPC) and Admit's first-use provisioning.
// A sign-in of an existing user and a role assigned later are not creations.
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
		{ID: external, Username: "cy"},
		{ID: provisioned.ID, Username: "di", Roles: []string{"reader"}},
	}
	if !slices.EqualFunc(*calls, want, func(a, b identity.CreatedUser) bool {
		return a.ID == b.ID && a.Username == b.Username && slices.Equal(a.Roles, b.Roles)
	}) {
		t.Fatalf("hook calls %+v, want %+v", *calls, want)
	}

	// Not creations: the external user's first sign-in, a provisioned user's next one, a role assigned later.
	for _, sub := range []string{"sub-cy", "sub-di"} {
		if _, err := identity.Admit(ctx, db, identity.Admission{
			Result: identity.Result{Issuer: extIssuer, Subject: sub, Username: "x"}, Roles: []string{"editor"}, Record: true}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Writer().ExecContext(ctx, `INSERT INTO assignments (user_id, role) VALUES ($1, 'editor')`, pw); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != len(want) {
		t.Fatalf("%d hook calls after sign-ins of existing users, want %d", len(*calls), len(want))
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
	if _, err := identity.CreateExternal(ctx, db, "cy", extIssuer, "sub-cy"); !errors.Is(err, errHook) {
		t.Errorf("CreateExternal: err %v, want the hook's", err)
	}
	if _, err := identity.Admit(ctx, db, identity.Admission{
		Result: identity.Result{Issuer: extIssuer, Subject: "sub-di", Username: "di"}, Roles: []string{"reader"}}); !errors.Is(err, errHook) {
		t.Errorf("Admit: err %v, want the hook's", err)
	}
	if len(*calls) != 4 {
		t.Errorf("%d hook calls, want 4", len(*calls))
	}
	for _, table := range []string{"users", "identities", "assignments"} {
		if n := count(t, db, table); n != 0 {
			t.Errorf("a refused creation left %d rows in %s", n, table)
		}
	}
}
