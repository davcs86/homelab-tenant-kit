package useradmin_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/useradmin"
)

// updatedAt reads a user's updated_at.
func updatedAt(t *testing.T, db *store.DB, userID string) int64 {
	t.Helper()
	var at int64
	if err := db.Reader().QueryRowContext(context.Background(), `SELECT updated_at FROM users WHERE id = $1`, userID).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

// stale sets a user's updated_at to 1, so a change that sets it shows as a move to now.
func stale(t *testing.T, db *store.DB, userID string) {
	t.Helper()
	if _, err := db.Writer().ExecContext(context.Background(), `UPDATE users SET updated_at = 1 WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
}

// TestUpdatedAtFollowsEveryChangeToAUser: a user's updated_at (spec 2026-12-09 §8.2, Phase 5b OQ-7) starts at
// created_at and moves on every change to the user's record: disable, enable, a password set, an identity linked,
// unlinked or relinked. A sign-in, which records only signed_in_at, leaves it, and so does an unlink that removes
// nothing.
func TestUpdatedAtFollowsEveryChangeToAUser(t *testing.T) {
	db, rs := kittest.OpenWith(t, kittest.AdminRolesYAML)
	ctx := context.Background()
	admin := useradmin.New(db, rs, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	host := useradmin.HostOperator
	const iss = "https://sso.example.test"
	create(t, db, "keeper", "admin") // keeps a manager while the others change
	before := time.Now().Unix()

	ana := create(t, db, "ana", "admin")
	cy, err := admin.CreateExternalUser(ctx, host, "cy", iss, "s-cy")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{ana, cy} {
		var created, updated int64
		if err := db.Reader().QueryRowContext(ctx, `SELECT created_at, updated_at FROM users WHERE id = $1`, id).Scan(&created, &updated); err != nil {
			t.Fatal(err)
		}
		if updated != created || created < before {
			t.Errorf("a new user's updated_at is %d, created_at %d (want equal, at least %d)", updated, created, before)
		}
	}

	moves := []struct {
		name string
		user string
		do   func() error
	}{
		{"disable", ana, func() error { return admin.SetDisabled(ctx, host, ana, true) }},
		{"enable", ana, func() error { return admin.SetDisabled(ctx, host, ana, false) }},
		{"password reset", ana, func() error { return admin.ResetPassword(ctx, host, ana, pw+"x") }},
		{"password change", ana, func() error { return local.ChangePassword(ctx, db, ana, pw+"y", "") }},
		{"link", ana, func() error { return admin.LinkIdentity(ctx, host, ana, iss, "s-ana") }},
		{"relink", ana, func() error { return admin.Relink(ctx, host, ana, iss, "s-ana-2") }},
		{"unlink", ana, func() error { return admin.Unlink(ctx, host, ana, iss) }},
	}
	for _, m := range moves {
		stale(t, db, m.user)
		if err := m.do(); err != nil {
			t.Fatalf("%s: %v", m.name, err)
		}
		if at := updatedAt(t, db, m.user); at < before {
			t.Errorf("%s left updated_at at %d, want at least %d", m.name, at, before)
		}
	}

	stays := []struct {
		name string
		user string
		do   func() error
	}{
		{"an unlink that removes nothing", ana, func() error { return admin.Unlink(ctx, host, ana, iss) }},
		{"a sign-in", cy, func() error {
			tx, err := db.Writer().BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			if err := identity.RecordSignIn(ctx, tx, cy, iss, "s-cy", "", time.Now()); err != nil {
				_ = tx.Rollback()
				return err
			}
			return tx.Commit()
		}},
	}
	for _, s := range stays {
		stale(t, db, s.user)
		if err := s.do(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if at := updatedAt(t, db, s.user); at != 1 {
			t.Errorf("%s moved updated_at to %d, want it left at 1", s.name, at)
		}
	}
}
