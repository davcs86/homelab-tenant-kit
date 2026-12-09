package sqlite_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/store/sqlite"
)

// snapshot is a directory's entries with each one's size, mode and modification time.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = fmt.Sprintf("%s %s %d", info.Mode(), info.ModTime().Format(time.RFC3339Nano), info.Size())
	}
	return out
}

func sameSnapshot(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := snapshot(t, dir)
	if len(got) != len(want) {
		t.Fatalf("%s holds %v, want %v", dir, got, want)
	}
	for name, w := range want {
		if got[name] != w {
			t.Fatalf("%s: %s is %q, was %q", dir, name, got[name], w)
		}
	}
}

// write makes a WAL database at path with one row in a table, through Open's writer, and leaves it open.
func write(t *testing.T, path string) (close func()) {
	t.Helper()
	w, r, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Exec(`CREATE TABLE notes (body TEXT); INSERT INTO notes VALUES ('kept')`); err != nil {
		t.Fatal(err)
	}
	return func() { _ = r.Close(); _ = w.Close() }
}

// readNote opens path read-only and returns the one row of notes.
func readNote(t *testing.T, path string) string {
	t.Helper()
	db, err := sqlite.OpenReadOnly(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var body string
	if err := db.QueryRow(`SELECT body FROM notes`).Scan(&body); err != nil {
		t.Fatal(err)
	}
	return body
}

func TestOpenReadOnlyCreatesNothing(t *testing.T) {
	ctx := context.Background()
	t.Run("missing directory", func(t *testing.T) {
		parent := t.TempDir()
		_, err := sqlite.OpenReadOnly(ctx, filepath.Join(parent, "data", "kit.db"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err %v, want fs.ErrNotExist", err)
		}
		sameSnapshot(t, parent, map[string]string{})
	})
	t.Run("missing file", func(t *testing.T) {
		dir := t.TempDir()
		_, err := sqlite.OpenReadOnly(ctx, filepath.Join(dir, "kit.db"))
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err %v, want fs.ErrNotExist", err)
		}
		sameSnapshot(t, dir, map[string]string{})
	})
	t.Run("empty file", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "kit.db")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		before := snapshot(t, dir)
		db, err := sqlite.OpenReadOnly(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%d schema rows, %v; want none", n, err)
		}
		_ = db.Close()
		sameSnapshot(t, dir, before)
	})
	t.Run("closed WAL database", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "kit.db")
		write(t, path)()
		before := snapshot(t, dir)
		if got := readNote(t, path); got != "kept" {
			t.Fatalf("read %q", got)
		}
		sameSnapshot(t, dir, before)
		if _, err := os.Stat(path + "-wal"); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("a WAL exists after a read-only open: %v", err)
		}
	})
	t.Run("WAL left by a crash", func(t *testing.T) {
		live, dir := t.TempDir(), t.TempDir()
		closeLive := write(t, filepath.Join(live, "kit.db"))
		defer closeLive()
		// A copy of the files while the writer holds them is what a killed process leaves.
		for _, suffix := range []string{"", "-wal", "-shm"} {
			b, err := os.ReadFile(filepath.Join(live, "kit.db"+suffix))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "kit.db"+suffix), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if info, err := os.Stat(filepath.Join(dir, "kit.db-wal")); err != nil || info.Size() == 0 {
			t.Fatalf("the copied WAL is empty or missing (%v): the row is not only in the WAL", err)
		}
		before := snapshot(t, dir)
		if got := readNote(t, filepath.Join(dir, "kit.db")); got != "kept" {
			t.Fatalf("read %q", got)
		}
		sameSnapshot(t, dir, before)
	})
	t.Run("writes refused", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "kit.db")
		write(t, path)()
		db, err := sqlite.OpenReadOnly(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(`INSERT INTO notes VALUES ('written')`); err == nil {
			t.Fatal("a write through OpenReadOnly succeeded")
		}
	})
}
