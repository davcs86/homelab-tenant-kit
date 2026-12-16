package session

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
)

// TestCreateTxRunsInTheCallersTransaction: CreateTx starts a session inside the caller's transaction, reading the roles
// there, so an SSO invite can spend its token, create and link the user, admit them and start their session at once
// (Review Focus 6): a later failure leaves no session and no user, and a commit gives a session with the policy of the
// roles written in the same transaction. A revoke in a rolled-back transaction ends nothing.
func TestCreateTxRunsInTheCallersTransaction(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.withPolicies(t, WithPolicies(fixed12h, map[string]Policy{"reader": sliding30d}))
	later := errors.New("a later step of the caller's transaction failed")
	invite := func(fail error) (token string, expires time.Time, err error) {
		t.Helper()
		tx, err := f.db.Writer().BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err != nil {
				_ = tx.Rollback()
			}
		}()
		id, err := identity.CreateUserTx(ctx, tx, "bo")
		if err != nil {
			return "", time.Time{}, err
		}
		if err := identity.Link(ctx, tx, id, "https://sso.example.test", "s-bo"); err != nil {
			return "", time.Time{}, err
		}
		res := identity.Result{Issuer: "https://sso.example.test", Subject: "s-bo", Username: "bo"}
		if _, err := identity.AdmitTx(ctx, tx, identity.Admission{Result: res, Roles: []string{"reader"}, Record: true,
			Accounts: identity.ExistingAccounts}); err != nil {
			return "", time.Time{}, err
		}
		if token, expires, err = f.m.CreateTx(ctx, tx, id, "oidc", Meta{DeviceLabel: "Firefox on Linux"}); err != nil {
			return "", time.Time{}, err
		}
		if fail != nil {
			return token, expires, fail
		}
		return token, expires, tx.Commit()
	}
	tok, _, err := invite(later)
	if !errors.Is(err, later) || tok == "" {
		t.Fatalf("invite: %q, %v", tok, err)
	}
	if _, err := f.m.Resolve(ctx, tok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("a rolled-back session resolves: %v", err)
	}
	var users int
	if err := f.db.Reader().QueryRow(`SELECT count(*) FROM users WHERE username = 'bo'`).Scan(&users); err != nil || users != 0 {
		t.Fatalf("%d users named bo after a rollback, %v", users, err)
	}
	tok, expires, err := invite(nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := f.now.Add(720 * time.Hour); !expires.Equal(want) {
		t.Fatalf("expires %v, want reader's %v: the roles were not read in the transaction", expires, want)
	}
	p, err := f.m.Resolve(ctx, tok)
	if err != nil || p.Username != "bo" || !slices.Equal(p.Roles, []string{"reader"}) || !p.SessionSliding {
		t.Fatalf("resolve: %+v, %v", p, err)
	}
	if infos, err := f.m.List(ctx, p.UserID); err != nil || len(infos) != 1 || infos[0].DeviceLabel != "Firefox on Linux" {
		t.Fatalf("list: %+v, %v", infos, err)
	}

	tx, err := f.db.Writer().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := identity.RevokeAll(ctx, tx, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.m.CreateTx(ctx, tx, p.UserID, "oidc", Meta{DeviceLabel: "<script>"}); !errors.Is(err, ErrDeviceLabel) {
		t.Fatalf("a malformed device label: %v", err)
	}
	if _, _, err := f.m.CreateTx(ctx, tx, "nobody", "oidc", Meta{}); err == nil {
		t.Fatal("a session for an unknown user")
	}
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		t.Fatal(err)
	}
	if _, err := f.m.Resolve(ctx, tok); err != nil {
		t.Fatalf("a rolled-back revoke ended the session: %v", err)
	}
}
