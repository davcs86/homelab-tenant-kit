package importer_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/importer"
	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/migrate/kit"
	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/store/sqlite"
)

// lockHelperEnv names the directory a helper process locks before it waits to be killed.
const lockHelperEnv = "TENANTKIT_IMPORTER_TEST_LOCK_DIR"

func TestMain(m *testing.M) {
	if dir := os.Getenv(lockHelperEnv); dir != "" {
		if _, err := importer.TakeLock(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Println("locked")
		time.Sleep(time.Minute) // Killed long before; it never releases the lock itself.
		os.Exit(3)
	}
	os.Exit(m.Run())
}

// legacySecret is a value in a legacy database that no error may print.
const legacySecret = "legacy-row-not-for-logs"

// writeDB makes a SQLite database at path with stmts through the kit's writer and returns a func that closes it.
func writeDB(t *testing.T, path string, stmts string) (close func()) {
	t.Helper()
	w, r, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Exec(stmts); err != nil {
		t.Fatal(err)
	}
	return func() { _ = r.Close(); _ = w.Close() }
}

// legacyDB makes a database at path with a table and a row the kit never wrote.
func legacyDB(t *testing.T, path string) {
	t.Helper()
	writeDB(t, path, `CREATE TABLE events (seq INTEGER PRIMARY KEY, body TEXT); INSERT INTO events (body) VALUES ('`+legacySecret+`')`)()
}

// kitDB makes the kit's database at path, migrated by the kit's stream.
func kitDB(t *testing.T, path string) {
	t.Helper()
	ctx := context.Background()
	db, err := store.Open(ctx, store.Config{Driver: "sqlite", DSN: path})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s, err := kit.Stream("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.Run(ctx, db, s); err != nil {
		t.Fatal(err)
	}
}

// crashCopy copies a database, its WAL and its shared memory into dir while a writer holds them open, as a
// killed process leaves them.
func crashCopy(t *testing.T, path, dir string) {
	t.Helper()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		b, err := os.ReadFile(path + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(path)+suffix), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// snapshot is every entry under dir with its size, mode and modification time.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out[p] = fmt.Sprintf("%s %s %d", info.Mode(), info.ModTime().Format(time.RFC3339Nano), info.Size())
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return out
	}
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameSnapshot(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := snapshot(t, dir)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%s changed:\n got %v\nwant %v", dir, got, want)
	}
}

func refusedNaming(t *testing.T, err error, file string) {
	t.Helper()
	if !errors.Is(err, importer.ErrLegacyData) {
		t.Fatalf("err %v, want ErrLegacyData", err)
	}
	if !strings.Contains(err.Error(), file) {
		t.Fatalf("err %v does not name %s", err, file)
	}
	for _, content := range []string{legacySecret, "events"} {
		if strings.Contains(err.Error(), content) {
			t.Fatalf("err %v prints the file's contents (%s)", err, content)
		}
	}
}

func TestGuardRefusesLegacyUnderKitName(t *testing.T) {
	t.Run("checkpointed", func(t *testing.T) {
		data := t.TempDir()
		legacyDB(t, filepath.Join(data, "hooks.db"))
		before := snapshot(t, data)
		refusedNaming(t, importer.Guard(data, "hooks.db", ""), filepath.Join(data, "hooks.db"))
		sameSnapshot(t, data, before)
	})
	t.Run("schema only in its WAL", func(t *testing.T) {
		live, data := t.TempDir(), t.TempDir()
		defer writeDB(t, filepath.Join(live, "hooks.db"), `CREATE TABLE events (body TEXT); INSERT INTO events VALUES ('`+legacySecret+`')`)()
		crashCopy(t, filepath.Join(live, "hooks.db"), data)
		before := snapshot(t, data)
		refusedNaming(t, importer.Guard(data, "hooks.db", "hooks.db"), filepath.Join(data, "hooks.db"))
		sameSnapshot(t, data, before)
	})
	t.Run("not a database", func(t *testing.T) {
		data := t.TempDir()
		if err := os.WriteFile(filepath.Join(data, "hooks.db"), []byte(legacySecret+strings.Repeat("x", 4096)), 0o600); err != nil {
			t.Fatal(err)
		}
		err := importer.Guard(data, "hooks.db", "")
		if err == nil || !strings.Contains(err.Error(), filepath.Join(data, "hooks.db")) || strings.Contains(err.Error(), legacySecret) {
			t.Fatalf("err %v, want a refusal naming the file without its contents", err)
		}
	})
}

func TestGuardRefusesImportFileInData(t *testing.T) {
	data := t.TempDir()
	kitDB(t, filepath.Join(data, "hooks.db"))
	legacyDB(t, filepath.Join(data, "webhooks.db"))
	before := snapshot(t, data)
	refusedNaming(t, importer.Guard(data, "hooks.db", "webhooks.db"), filepath.Join(data, "webhooks.db"))
	sameSnapshot(t, data, before)

	// Any file under that name is refused, whatever it holds.
	empty := t.TempDir()
	if err := os.WriteFile(filepath.Join(empty, "webhooks.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	refusedNaming(t, importer.Guard(empty, "hooks.db", "webhooks.db"), filepath.Join(empty, "webhooks.db"))

	// IMPORT_FILE is a plain file name; a path or a dot-name (the kit's own files) is refused before any look.
	for _, name := range []string{"../webhooks.db", "sub/webhooks.db", ".tenantkit-import.lock", "."} {
		if err := importer.Guard(t.TempDir(), "hooks.db", name); err == nil || !strings.Contains(err.Error(), "IMPORT_FILE") {
			t.Errorf("IMPORT_FILE %q: err %v, want a refusal naming IMPORT_FILE", name, err)
		}
	}
}

func TestGuardIgnoresPreRestoreAndEmptyKitFile(t *testing.T) {
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "hooks.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	legacyDB(t, filepath.Join(data, "hooks.db.pre-restore"))
	legacyDB(t, filepath.Join(data, "webhooks.db.pre-restore"))
	if err := os.Mkdir(filepath.Join(data, ".tenantkit-import-scratch"), 0o700); err != nil {
		t.Fatal(err)
	}
	legacyDB(t, filepath.Join(data, ".tenantkit-import-scratch", "webhooks.db"))
	lock, err := importer.TakeLock(data)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	before := snapshot(t, data)
	if err := importer.Guard(data, "hooks.db", "webhooks.db"); err != nil {
		t.Fatal(err)
	}
	sameSnapshot(t, data, before)
}

func TestGuardAcceptsAKitDatabase(t *testing.T) {
	data := t.TempDir()
	kitDB(t, filepath.Join(data, "hooks.db"))
	before := snapshot(t, data)
	for _, importFile := range []string{"", "hooks.db", "webhooks.db"} {
		if err := importer.Guard(data, "hooks.db", importFile); err != nil {
			t.Fatalf("IMPORT_FILE %q: %v", importFile, err)
		}
	}
	sameSnapshot(t, data, before)

	parent := t.TempDir()
	if err := importer.Guard(filepath.Join(parent, "data"), "hooks.db", "webhooks.db"); err != nil {
		t.Fatalf("a missing DATA_DIR: %v", err)
	}
	if entries, _ := os.ReadDir(parent); len(entries) != 0 {
		t.Fatalf("the guard created %v", entries)
	}
}

func TestLockRefusesSecondHolderAtOnce(t *testing.T) {
	data := t.TempDir()
	first, err := importer.TakeLock(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, ".tenantkit-import.lock")); err != nil {
		t.Fatalf("no lock file: %v", err)
	}
	begin := time.Now()
	if _, err := importer.TakeLock(data); !errors.Is(err, importer.ErrLocked) {
		t.Fatalf("second holder: err %v, want ErrLocked", err)
	}
	if d := time.Since(begin); d > time.Second {
		t.Fatalf("the refusal took %s, want it at once", d)
	}
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	again, err := importer.TakeLock(data)
	if err != nil {
		t.Fatalf("after Release: %v", err)
	}
	if err := again.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestLockReleasedWhenProcessExits(t *testing.T) {
	data := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), lockHelperEnv+"="+data)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil || line != "locked\n" {
		t.Fatalf("helper said %q, %v", line, err)
	}
	if _, err := importer.TakeLock(data); !errors.Is(err, importer.ErrLocked) {
		t.Fatalf("while the helper holds it: err %v, want ErrLocked", err)
	}
	// Killed, as an out-of-memory kill would: the helper never calls Release.
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	lock, err := importer.TakeLock(data)
	if err != nil {
		t.Fatalf("after the holder exited: %v", err)
	}
	_ = lock.Release()
}

func TestStatusMissingFilePrintsNoMarker(t *testing.T) {
	ctx := context.Background()
	data := t.TempDir()
	present, err := importer.Status(ctx, data, "hooks.db")
	if err != nil || present {
		t.Fatalf("present %t, err %v; want no marker", present, err)
	}
	if entries, _ := os.ReadDir(data); len(entries) != 0 {
		t.Fatalf("Status created %v", entries)
	}

	parent := t.TempDir()
	present, err = importer.Status(ctx, filepath.Join(parent, "data"), "hooks.db")
	if err != nil || present {
		t.Fatalf("a missing DATA_DIR: present %t, err %v; want no marker", present, err)
	}
	if entries, _ := os.ReadDir(parent); len(entries) != 0 {
		t.Fatalf("Status created %v", entries)
	}
}

func TestStatusWritesNothing(t *testing.T) {
	ctx := context.Background()
	status := func(t *testing.T, data string, want bool) {
		t.Helper()
		before := snapshot(t, data)
		present, err := importer.Status(ctx, data, "hooks.db")
		if err != nil || present != want {
			t.Fatalf("present %t, err %v; want %t", present, err, want)
		}
		sameSnapshot(t, data, before)
	}
	t.Run("kit database without the table", func(t *testing.T) {
		data := t.TempDir()
		kitDB(t, filepath.Join(data, "hooks.db"))
		status(t, data, false)
	})
	t.Run("empty marker table", func(t *testing.T) {
		data := t.TempDir()
		kitDB(t, filepath.Join(data, "hooks.db"))
		writeDB(t, filepath.Join(data, "hooks.db"), `CREATE TABLE tenantkit_import (imported_at TEXT)`)()
		status(t, data, false)
	})
	t.Run("marker row", func(t *testing.T) {
		data := t.TempDir()
		kitDB(t, filepath.Join(data, "hooks.db"))
		writeDB(t, filepath.Join(data, "hooks.db"), `CREATE TABLE tenantkit_import (imported_at TEXT); INSERT INTO tenantkit_import VALUES ('now')`)()
		status(t, data, true)
	})
	t.Run("marker row only in the WAL a crash left", func(t *testing.T) {
		live, data := t.TempDir(), t.TempDir()
		kitDB(t, filepath.Join(live, "hooks.db"))
		defer writeDB(t, filepath.Join(live, "hooks.db"), `CREATE TABLE tenantkit_import (imported_at TEXT); INSERT INTO tenantkit_import VALUES ('now')`)()
		crashCopy(t, filepath.Join(live, "hooks.db"), data)
		status(t, data, true)
	})
}
