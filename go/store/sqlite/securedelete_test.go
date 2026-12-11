package sqlite_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// TestSecureDeleteZeroesDeletedRows: with store_options.secure_delete (spec 2026-12-09 G22) a deleted row's bytes are
// overwritten, so after a checkpoint neither the database file nor its WAL holds them. Without the option they stay,
// which shows the test can see the difference.
func TestSecureDeleteZeroesDeletedRows(t *testing.T) {
	for _, secure := range []bool{true, false} {
		dir := t.TempDir()
		ctx := context.Background()
		db, err := store.Open(ctx, store.Config{Driver: "sqlite", DataDir: dir, Name: "svc", SecureDelete: secure})
		if err != nil {
			t.Fatal(err)
		}
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			t.Fatal(err)
		}
		marker := hex.EncodeToString(raw)
		w := db.Writer()
		for _, q := range []string{"CREATE TABLE t (id INTEGER PRIMARY KEY, v TEXT)", "INSERT INTO t (id, v) VALUES (1, 'kept')",
			"INSERT INTO t (id, v) VALUES (2, '" + marker + "')", "INSERT INTO t (id, v) VALUES (3, 'kept')"} {
			if _, err := w.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := w.ExecContext(ctx, "DELETE FROM t WHERE id = 2"); err != nil {
			t.Fatal(err)
		}
		var busy, logFrames, checkpointed int
		if err := w.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed); err != nil {
			t.Fatal(err)
		}
		if busy != 0 {
			t.Fatalf("secure_delete %v: the checkpoint was blocked", secure)
		}
		var found []string
		for _, name := range []string{"svc.db", "svc.db-wal"} {
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if bytes.Contains(b, []byte(marker)) {
				found = append(found, name)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		switch {
		case secure && len(found) > 0:
			t.Errorf("secure_delete on: the deleted row's bytes remain in %v", found)
		case !secure && len(found) == 0:
			t.Errorf("secure_delete off: the deleted row's bytes are gone, so this test cannot tell the option's effect")
		}
	}
}

// TestSecureDeletePragmaReadsOne: the writer reads secure_delete 1 with the option and 0 without it, the SQLite default
// v1.2 tenants keep.
func TestSecureDeletePragmaReadsOne(t *testing.T) {
	for secure, want := range map[bool]int{true: 1, false: 0} {
		ctx := context.Background()
		db, err := store.Open(ctx, store.Config{Driver: "sqlite", DataDir: t.TempDir(), Name: "svc", SecureDelete: secure})
		if err != nil {
			t.Fatal(err)
		}
		var got int
		if err := db.Writer().QueryRowContext(ctx, "PRAGMA secure_delete").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("SecureDelete %v: writer secure_delete = %d, want %d", secure, got, want)
		}
	}
}
