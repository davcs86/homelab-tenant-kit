package identity_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

var errLater = errors.New("a later step of the caller's transaction failed")

// inTx runs steps in one write transaction and commits it only when every step succeeds.
func inTx(t *testing.T, db *store.DB, steps func(tx *sql.Tx) error) error {
	t.Helper()
	tx, err := db.Writer().BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := steps(tx); err != nil {
		if rerr := tx.Rollback(); rerr != nil {
			t.Fatal(rerr)
		}
		return err
	}
	return tx.Commit()
}

// TestCreateUserTxSeedsAssignmentsInTheCallersTransaction: CreateUserTx adds a user with no credential, whose roles are
// assignments (OQ-7), and a later failure in the caller's transaction leaves no trace of it.
func TestCreateUserTxSeedsAssignmentsInTheCallersTransaction(t *testing.T) {
	db, _ := kittest.Open(t)
	ctx := context.Background()
	var id string
	err := inTx(t, db, func(tx *sql.Tx) error {
		var err error
		if id, err = identity.CreateUserTx(ctx, tx, "ana", "reader"); err != nil {
			t.Fatal(err)
		}
		if roles, err := acl.UserRolesTx(ctx, tx, id); err != nil || !slices.Equal(roles, []string{"reader"}) {
			t.Fatalf("roles in the transaction: %v, %v", roles, err)
		}
		return errLater
	})
	if !errors.Is(err, errLater) {
		t.Fatal(err)
	}
	if u, a := count(t, db, "users"), count(t, db, "assignments"); u != 0 || a != 0 {
		t.Fatalf("a rolled-back creation left %d users, %d assignments", u, a)
	}
	if err := inTx(t, db, func(tx *sql.Tx) (err error) {
		id, err = identity.CreateUserTx(ctx, tx, "Ana", "reader", "editor")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	u, err := identity.Lookup(ctx, db, id)
	if err != nil || u.Username != "ana" || u.Disabled {
		t.Fatalf("created user %+v, %v", u, err)
	}
	if roles, err := acl.UserRoles(ctx, db, id); err != nil || !slices.Equal(roles, []string{"editor", "reader"}) {
		t.Fatalf("roles %v, %v; want the assignments", roles, err)
	}
	if n := count(t, db, "identities"); n != 0 {
		t.Fatalf("%d identities; CreateUserTx gives no credential", n)
	}
	for name, c := range map[string]struct {
		username string
		roles    []string
		want     error
	}{
		"taken, ignoring case": {"ANA", nil, identity.ErrUsernameTaken},
		"bad username":         {"has space", nil, identity.ErrUsernameFormat},
		"non-ASCII username":   {"anä", nil, identity.ErrUsernameFormat},
		"no username":          {"", nil, identity.ErrUsernameFormat},
		"unknown role":         {"bo", []string{"reader", "owner"}, acl.ErrUnknownRole},
	} {
		if err := inTx(t, db, func(tx *sql.Tx) error {
			_, err := identity.CreateUserTx(ctx, tx, c.username, c.roles...)
			return err
		}); !errors.Is(err, c.want) {
			t.Errorf("%s: err %v, want %v", name, err, c.want)
		}
	}
	if u, a := count(t, db, "users"), count(t, db, "assignments"); u != 1 || a != 2 {
		t.Fatalf("refusals wrote rows: %d users, %d assignments", u, a)
	}
}

// TestAdmitTxRunsInTheCallersTransaction: AdmitTx makes Admit's decision inside the caller's transaction, so a later
// failure there rolls back the user it created, the identity and the roles it recorded, and a refusal for no role group
// clears a holder's roles only if the caller commits.
func TestAdmitTxRunsInTheCallersTransaction(t *testing.T) {
	db, _ := kittest.Open(t)
	ctx := context.Background()
	res := identity.Result{Issuer: extIssuer, Subject: "s1", Username: "ana"}
	err := inTx(t, db, func(tx *sql.Tx) error {
		a, err := identity.AdmitTx(ctx, tx, identity.Admission{Result: res, Roles: []string{"reader"}, Record: true})
		if err != nil || !a.Created || a.Username != "ana" {
			t.Fatalf("AdmitTx: %+v, %v", a, err)
		}
		return errLater
	})
	if !errors.Is(err, errLater) {
		t.Fatal(err)
	}
	if u, i, r := count(t, db, "users"), count(t, db, "identities"), count(t, db, "directory_roles"); u+i+r != 0 {
		t.Fatalf("a rolled-back admission left %d users, %d identities, %d directory roles", u, i, r)
	}
	// The invite's shape: a user created without a credential, linked, then admitted, in one transaction.
	var admitted identity.Admitted
	if err := inTx(t, db, func(tx *sql.Tx) error {
		id, err := identity.CreateUserTx(ctx, tx, "ana")
		if err != nil {
			return err
		}
		if err := identity.Link(ctx, tx, id, extIssuer, "s1"); err != nil {
			return err
		}
		admitted, err = identity.AdmitTx(ctx, tx, identity.Admission{Result: res, Roles: []string{"reader"}, Record: true,
			Accounts: identity.ExistingAccounts})
		if err == nil && (admitted.ID != id || admitted.Created) {
			t.Fatalf("admitted %+v, want the linked user %s", admitted, id)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if roles, err := acl.UserRoles(ctx, db, admitted.ID); err != nil || !slices.Equal(roles, []string{"reader"}) {
		t.Fatalf("roles %v, %v; want the recorded directory roles", roles, err)
	}
	// A refusal for no role group answers with the holder; the roles it cleared go with the caller's rollback.
	err = inTx(t, db, func(tx *sql.Tx) error {
		a, err := identity.AdmitTx(ctx, tx, identity.Admission{Result: res, Record: true})
		if a.ID != admitted.ID {
			t.Fatalf("refused holder %+v, want %s", a, admitted.ID)
		}
		return err
	})
	if !errors.Is(err, identity.ErrNoRole) {
		t.Fatalf("err %v, want ErrNoRole", err)
	}
	if r := count(t, db, "directory_roles"); r != 1 {
		t.Fatalf("%d directory roles after a rolled-back refusal, want 1", r)
	}
	for name, a := range map[string]identity.Admission{
		"local issuer": {Result: identity.Result{Issuer: identity.LocalIssuer, Subject: "s2", Username: "bo"}, Roles: []string{"reader"}},
		"no subject":   {Result: identity.Result{Issuer: extIssuer, Username: "bo"}, Roles: []string{"reader"}},
		"bad accounts": {Result: identity.Result{Issuer: extIssuer, Subject: "s2", Username: "bo"}, Roles: []string{"reader"}, Accounts: "all"},
	} {
		if err := inTx(t, db, func(tx *sql.Tx) error {
			_, err := identity.AdmitTx(ctx, tx, a)
			return err
		}); err == nil {
			t.Errorf("%s: admitted", name)
		}
	}
}
