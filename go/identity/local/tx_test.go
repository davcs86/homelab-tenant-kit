package local_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/identity/local"
	"github.com/davcs86/homelab-tenant-kit/go/internal/kittest"
)

// TestSetPasswordTxRunsInTheCallersTransaction: SetPasswordTx sets the password and ends the other sessions inside the
// caller's transaction, so a later failure there keeps the old password and every session; committed, it is
// ChangePassword.
func TestSetPasswordTxRunsInTheCallersTransaction(t *testing.T) {
	db, _ := kittest.Open(t)
	ctx := context.Background()
	id, err := local.Create(ctx, db, "ana", pw)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"keep", "other"} {
		if _, err := db.Writer().ExecContext(ctx, `INSERT INTO sessions (token_hash, id, user_id, source, created_at, last_seen_at, expires_at)
			VALUES ($1, $1, $2, 'local', 0, 0, 9e9)`, h, id); err != nil {
			t.Fatal(err)
		}
	}
	next := strings.Repeat("n", 16)
	later := errors.New("a later step of the caller's transaction failed")
	run := func(password string, fail error) error {
		t.Helper()
		tx, err := db.Writer().BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := local.SetPasswordTx(ctx, tx, id, password, "keep"); err != nil {
			_ = tx.Rollback()
			return err
		}
		if fail != nil {
			if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
				t.Fatal(err)
			}
			return fail
		}
		return tx.Commit()
	}
	src := local.NewSource(db)
	if err := run(next, later); !errors.Is(err, later) {
		t.Fatal(err)
	}
	if _, err := src.Authenticate(ctx, "ana", pw); err != nil {
		t.Fatalf("the old password after a rollback: %v", err)
	}
	if n := count(t, db, "SELECT count(*) FROM sessions"); n != 2 {
		t.Fatalf("%d sessions after a rollback, want 2", n)
	}
	if err := run("short", nil); !errors.Is(err, local.ErrPasswordLength) {
		t.Fatalf("short password: %v", err)
	}
	if err := run(next, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Authenticate(ctx, "ana", next); err != nil {
		t.Fatalf("the new password: %v", err)
	}
	if _, err := src.Authenticate(ctx, "ana", pw); !errors.Is(err, identity.ErrInvalidCredentials) {
		t.Fatalf("the old password still works: %v", err)
	}
	if n := count(t, db, "SELECT count(*) FROM sessions WHERE token_hash = 'keep'") + count(t, db, "SELECT count(*) FROM sessions"); n != 2 {
		t.Fatal("want only the kept session left")
	}
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := local.SetPasswordTx(ctx, tx, "nobody", next, ""); !errors.Is(err, identity.ErrNoUser) {
		t.Fatalf("unknown user: %v", err)
	}
}
