package admincli_test

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
)

// TestCLICreationRunsTheUserCreatedHook (kit v1.4.2, owner decision 2026-12-16): the admin CLI's create runs the
// tenant's user-created hook once, in the creation's transaction, with the new user and the roles given; its error
// fails the command and leaves no user. assign is not a creation. create-external leaves the hook to the person's
// first sign-in (kit v1.5.2), so it neither calls it nor fails on it.
func TestCLICreationRunsTheUserCreatedHook(t *testing.T) {
	c := newCLI(t)
	var calls []identity.CreatedUser
	var fail error
	identity.SetUserCreatedHook(func(ctx context.Context, tx *sql.Tx, u identity.CreatedUser) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE id = $1`, u.ID).Scan(&n); err != nil || n != 1 {
			t.Errorf("the hook does not see its user in its transaction: %d, %v", n, err)
		}
		calls = append(calls, u)
		return fail
	})
	t.Cleanup(func() { identity.SetUserCreatedHook(nil) })

	c.must(t, pw+"\n", "create", "pam", "--role", "reader")
	c.must(t, "", "create-external", "sam", "--issuer", "https://sso.example.test", "--subject", "sub-sam")
	c.must(t, "", "assign", "pam", "editor")
	got := make([]string, len(calls))
	for i, u := range calls {
		got[i] = u.Username + " " + strings.Join(u.Roles, ",")
	}
	if want := []string{"pam reader"}; !slices.Equal(got, want) {
		t.Fatalf("hook calls %q, want %q", got, want)
	}

	fail = errors.New("the tenant refused")
	if err := c.run(pw+"\n", "create", "ray", "--role", "reader"); !errors.Is(err, fail) {
		t.Errorf("create with a failing hook: %v", err)
	}
	c.must(t, "", "create-external", "sid", "--issuer", "https://sso.example.test", "--subject", "sub-sid")
	if n := c.users(t); n != 3 {
		t.Errorf("%d users after a refused create and a create-external, want 3", n)
	}
	if len(calls) != 2 {
		t.Errorf("%d hook calls, want 2: pam's and ray's refused one", len(calls))
	}
}
