package importer_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/importer"
	"github.com/davcs86/homelab-tenant-kit/go/importer/importertest"
	"github.com/davcs86/homelab-tenant-kit/go/migrate"
	"github.com/davcs86/homelab-tenant-kit/go/migrate/kit"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// noteSource imports importertest's notes into imported_notes. problems are what Check reports; panics makes Import
// panic, as a process killed mid-import stops.
type noteSource struct {
	problems []importer.Problem
	panics   bool
}

func (noteSource) Identify(ctx context.Context, src *sql.DB) (importer.SourceID, error) {
	var n int
	if err := src.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'notes'`).Scan(&n); err != nil || n != 1 {
		return importer.SourceID{}, errors.New("not a notes database")
	}
	return importer.SourceID{Kind: "sqlite_master_sha256", Value: "notes-v1"}, nil
}

func (s noteSource) PreFlight(context.Context, *sql.DB) ([]importer.Problem, error) {
	return s.problems, nil
}

func (s noteSource) Import(ctx context.Context, tx *sql.Tx, src *sql.DB) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE imported_notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL)`); err != nil {
		return err
	}
	rows, err := src.QueryContext(ctx, `SELECT id, body FROM notes`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var body string
		if err := rows.Scan(&id, &body); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO imported_notes VALUES ($1, $2)`, id, body); err != nil {
			return err
		}
	}
	if s.panics {
		panic("killed mid-import")
	}
	return rows.Err()
}

func (s noteSource) Check(ctx context.Context, tx *sql.Tx, src *sql.DB) (importer.Counts, []importer.Problem, error) {
	var n int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM imported_notes`).Scan(&n); err != nil {
		return nil, nil, err
	}
	return importer.Counts{"notes": n}, s.problems, nil
}

// fixture is a kit database in data and a legacy source in from, as a cutover mounts them.
type fixture struct {
	data, from string
	s          importer.Settings
	db         *store.DB
	log        *bytes.Buffer
}

func newFixture(t *testing.T, rows int) *fixture {
	t.Helper()
	f := &fixture{data: t.TempDir(), from: t.TempDir(), log: &bytes.Buffer{}}
	f.s = importer.Settings{DataDir: f.data, From: f.from, File: "legacy.db"}
	if rows >= 0 {
		importertest.Legacy(t, filepath.Join(f.from, "legacy.db"), rows)
	}
	f.reopen(t)
	return f
}

// reopen opens the kit database, as each start does, after closing the last one.
func (f *fixture) reopen(t *testing.T) {
	t.Helper()
	if f.db != nil {
		_ = f.db.Close()
	}
	ctx := context.Background()
	db, err := store.Open(ctx, store.Config{Driver: "sqlite", DataDir: f.data, Name: "hooks"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := kit.Stream("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate.Run(ctx, db, s); err != nil {
		t.Fatal(err)
	}
	f.db = db
}

func (f *fixture) run(t *testing.T, src importer.Source) (importer.Outcome, error) {
	t.Helper()
	return importer.Run(context.Background(), f.db, f.s, src, slog.New(slog.NewJSONHandler(f.log, nil)))
}

func (f *fixture) marker(t *testing.T) bool {
	t.Helper()
	present, err := importer.Status(context.Background(), f.data, "hooks.db")
	if err != nil {
		t.Fatal(err)
	}
	return present
}

func refusedWith(t *testing.T, err error, code string) {
	t.Helper()
	var r *importer.Refusal
	if !errors.As(err, &r) || r.Code != code {
		t.Fatalf("err %v, want refusal %s", err, code)
	}
}

// copies counts the copies an import starts.
func copies(t *testing.T) *int {
	t.Helper()
	n := new(int)
	importer.SetBeforeCopy(t, func() { *n++ })
	return n
}

func scratchGone(t *testing.T, data string) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(data, ".tenantkit-import-scratch")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the scratch directory is still there: %v", err)
	}
}

func TestImportWritesTheMarkerAndClearsPending(t *testing.T) {
	f := newFixture(t, 3)
	out, err := f.run(t, noteSource{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Counts["notes"] != 3 || !f.marker(t) {
		t.Fatalf("counts %v, marker %t; want 3 notes and the marker", out.Counts, f.marker(t))
	}
	if err := importer.RefuseWhilePending(context.Background(), f.data, "hooks.db"); err != nil {
		t.Fatalf("pending after the marker: %v", err)
	}
	var n int
	if err := f.db.Reader().QueryRow(`SELECT count(*) FROM imported_notes`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("%d imported rows, %v", n, err)
	}
	if !strings.Contains(f.log.String(), `"msg":"import complete: marker written"`) {
		t.Fatalf("no marker line in the log:\n%s", f.log)
	}
	scratchGone(t, f.data)
}

func TestRefusedImportStaysUpServingOnlyHealthz(t *testing.T) {
	srv := httptest.NewServer((&importer.Refusal{Code: importer.CodeNoImporter}).Handler())
	defer srv.Close()
	get := func(method, path string) (int, http.Header, string) {
		req, err := http.NewRequest(method, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, res.Header, string(b)
	}
	code, header, body := get(http.MethodGet, "/healthz")
	if code != http.StatusServiceUnavailable || body != "{\"status\":\"unavailable\",\"reason\":\"no_importer\"}\n" ||
		header.Get("Content-Type") != "application/json" || header.Get("Cache-Control") != "no-store" {
		t.Fatalf("GET /healthz: %d %v %q", code, header, body)
	}
	for _, path := range []string{"/", "/mcp", "/tenantkit.identity.v1.SessionService/SignIn", "/healthz/api"} {
		if code, _, _ := get(http.MethodGet, path); code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", path, code)
		}
	}
}

func TestRefusalIsNotRetriedUnlessRetryable(t *testing.T) {
	t.Run("not retryable", func(t *testing.T) {
		f := newFixture(t, 1)
		n := copies(t)
		_, err := f.run(t, importer.NoSource{})
		refusedWith(t, err, importer.CodeNoImporter)
		for range 2 {
			f.reopen(t)
			_, err = f.run(t, noteSource{})
			refusedWith(t, err, importer.CodeNoImporter)
		}
		if *n != 1 {
			t.Fatalf("%d copies, want 1: a refusal is not retried", *n)
		}
		if lines := strings.Count(f.log.String(), `"msg":"import refused"`); lines != 3 {
			t.Fatalf("%d refusal lines for 3 starts, want one each:\n%s", lines, f.log)
		}
		scratchGone(t, f.data)
	})
	t.Run("low disk retries", func(t *testing.T) {
		f := newFixture(t, 1)
		importer.SetFreeBytes(t, func(string) (uint64, error) { return 0, nil })
		_, err := f.run(t, noteSource{})
		refusedWith(t, err, importer.CodeLowDisk)
		importer.SetFreeBytes(t, func(string) (uint64, error) { return 1 << 40, nil })
		f.reopen(t)
		if _, err := f.run(t, noteSource{}); err != nil {
			t.Fatalf("the retry: %v", err)
		}
		if !f.marker(t) {
			t.Fatal("no marker after the retry")
		}
	})
}

// crash runs an import that panics, leaving no outcome, as a killed process does.
func crash(t *testing.T, f *fixture) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("the import did not crash")
		}
	}()
	_, _ = f.run(t, noteSource{panics: true})
}

func TestCrashedAttemptCountsAndSecondIsRefused(t *testing.T) {
	f := newFixture(t, 2)
	crash(t, f)
	f.reopen(t)
	crash(t, f) // The first crash is counted; this start tries again.
	f.reopen(t)
	_, err := f.run(t, noteSource{})
	refusedWith(t, err, importer.CodeCrashedTwice)
	if f.marker(t) {
		t.Fatal("a marker after crashes")
	}

	// A crash on another source does not count toward this one's.
	g := newFixture(t, 2)
	crash(t, g)
	importertest.Legacy(t, filepath.Join(g.from, "other.db"), 5)
	if err := os.Rename(filepath.Join(g.from, "other.db"), filepath.Join(g.from, "legacy.db")); err != nil {
		t.Fatal(err)
	}
	g.reopen(t)
	crash(t, g)
	g.reopen(t)
	if _, err := g.run(t, noteSource{}); err != nil {
		t.Fatalf("one crash on this source: %v", err)
	}
}

func TestMarkerOnlyWithImportAndCheckInOneTransaction(t *testing.T) {
	f := newFixture(t, 3)
	problem := importer.Problem{Code: "count_mismatch", ID: "note-7"}
	out, err := f.run(t, noteSource{problems: []importer.Problem{problem}})
	refusedWith(t, err, importer.CodeCheckFailed)
	var printed strings.Builder
	if err := out.Print(&printed); err != nil || printed.String() != "rows notes: 3\nproblems: 1\ncount_mismatch note-7\n" {
		t.Fatalf("printed %q, %v; want the counts, then the problem by id", printed.String(), err)
	}
	if f.marker(t) {
		t.Fatal("a marker although Check failed")
	}
	var n int
	if err := f.db.Reader().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name IN ('imported_notes', 'tenantkit_import')`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d of imported_notes and tenantkit_import exist, %v: the import was not rolled back", n, err)
	}
	if strings.Contains(f.log.String(), "note-7") {
		t.Fatalf("the log holds a problem's id:\n%s", f.log)
	}
}

func TestMissingSourceWithMarkerIsIgnored(t *testing.T) {
	f := newFixture(t, 2)
	if _, err := f.run(t, noteSource{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.from, "legacy.db")); err != nil {
		t.Fatal(err)
	}
	f.reopen(t)
	f.log.Reset()
	n := copies(t)
	if _, err := f.run(t, noteSource{}); err != nil {
		t.Fatalf("a missing source with the marker: %v", err)
	}
	if lines := strings.Count(f.log.String(), "\n"); lines != 1 || !strings.Contains(f.log.String(), "source is missing") {
		t.Fatalf("want one line saying the source is missing:\n%s", f.log)
	}
	if *n != 0 || !f.marker(t) {
		t.Fatalf("%d copies, marker %t; want none and the marker kept", *n, f.marker(t))
	}
}

func TestChangedSourceWithMarkerIsRefused(t *testing.T) {
	f := newFixture(t, 2)
	if _, err := f.run(t, noteSource{}); err != nil {
		t.Fatal(err)
	}
	f.reopen(t)
	if _, err := f.run(t, noteSource{}); err != nil {
		t.Fatalf("the same source again: %v", err)
	}
	importertest.Legacy(t, filepath.Join(f.from, "other.db"), 3)
	if err := os.Rename(filepath.Join(f.from, "other.db"), filepath.Join(f.from, "legacy.db")); err != nil {
		t.Fatal(err)
	}
	f.reopen(t)
	_, err := f.run(t, noteSource{})
	refusedWith(t, err, importer.CodeSourceChanged)
}

func TestMissingSourceWithoutMarkerIsRefused(t *testing.T) {
	f := newFixture(t, -1)
	_, err := f.run(t, noteSource{})
	refusedWith(t, err, importer.CodeSourceMissing)

	g := newFixture(t, -1)
	if err := os.WriteFile(filepath.Join(g.from, "legacy.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = g.run(t, noteSource{})
	refusedWith(t, err, importer.CodeSourceMissing)
	if g.marker(t) {
		t.Fatal("an empty source gave a marker")
	}
}

func TestCopyRetriesOnChange(t *testing.T) {
	f := newFixture(t, 3)
	n := 0
	importer.SetBeforeCopy(t, func() {
		if n++; n == 1 {
			importertest.Legacy(t, filepath.Join(f.from, "other.db"), 4)
			if err := os.Rename(filepath.Join(f.from, "other.db"), filepath.Join(f.from, "legacy.db")); err != nil {
				t.Fatal(err)
			}
		}
	})
	out, err := f.run(t, noteSource{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || out.Counts["notes"] != 4 {
		t.Fatalf("%d copies and %v notes; want a second copy of the changed source", n, out.Counts)
	}

	// A source that keeps changing is refused rather than copied forever.
	g := newFixture(t, 1)
	importer.SetBeforeCopy(t, func() {
		importertest.Legacy(t, filepath.Join(g.from, "other.db"), 1)
		if err := os.Rename(filepath.Join(g.from, "other.db"), filepath.Join(g.from, "legacy.db")); err != nil {
			t.Fatal(err)
		}
	})
	_, err = g.run(t, noteSource{})
	refusedWith(t, err, importer.CodeSourceChanged)
	scratchGone(t, g.data)
}

func TestLowDiskRefusesBeforeCopying(t *testing.T) {
	f := newFixture(t, 50)
	info, err := os.Stat(filepath.Join(f.from, "legacy.db"))
	if err != nil {
		t.Fatal(err)
	}
	need := uint64(3*info.Size() + 64<<20)
	var asked string
	importer.SetFreeBytes(t, func(dir string) (uint64, error) { asked = dir; return need - 1, nil })
	n := copies(t)
	_, err = f.run(t, noteSource{})
	refusedWith(t, err, importer.CodeLowDisk)
	if *n != 0 || asked != f.data {
		t.Fatalf("%d copies, free space asked of %q; want none and DATA_DIR", *n, asked)
	}
	scratchGone(t, f.data)
	importer.SetFreeBytes(t, func(string) (uint64, error) { return need, nil })
	f.reopen(t)
	if _, err := f.run(t, noteSource{}); err != nil {
		t.Fatalf("exactly three times the source plus the margin: %v", err)
	}
}

func TestScratchLeftoverDeletedOnNextServe(t *testing.T) {
	f := newFixture(t, 1)
	f.s.From = "" // A start without IMPORT_FROM.
	scratch := filepath.Join(f.data, ".tenantkit-import-scratch")
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	importertest.Legacy(t, filepath.Join(scratch, "legacy.db"), 1)
	if _, err := f.run(t, noteSource{}); err != nil {
		t.Fatal(err)
	}
	scratchGone(t, f.data)
	var n int
	if err := f.db.Reader().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name LIKE 'tenantkit_import%'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d import tables without IMPORT_FROM, %v", n, err)
	}
}

func TestUnknownSourceRefused(t *testing.T) {
	f := newFixture(t, -1)
	writeDB(t, filepath.Join(f.from, "legacy.db"), `CREATE TABLE events (body TEXT); INSERT INTO events VALUES ('`+legacySecret+`')`)()
	_, err := f.run(t, noteSource{})
	refusedWith(t, err, importer.CodeSourceUnknown)
	if strings.Contains(f.log.String(), legacySecret) || strings.Contains(err.Error(), legacySecret) {
		t.Fatal("the refusal prints the source's contents")
	}
	scratchGone(t, f.data)
}

func TestCorruptSourceRefusedAsIntegrity(t *testing.T) {
	f := newFixture(t, -1)
	if err := os.WriteFile(filepath.Join(f.from, "legacy.db"), []byte(strings.Repeat(legacySecret, 512)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := f.run(t, noteSource{})
	refusedWith(t, err, importer.CodeIntegrity)
	if strings.Contains(f.log.String(), legacySecret) || strings.Contains(err.Error(), legacySecret) {
		t.Fatal("the refusal prints the source's contents")
	}
}

func TestAdminAndMigrateRefuseWhilePending(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t, 1)
	if err := importer.RefuseWhilePending(ctx, f.data, "hooks.db"); err != nil {
		t.Fatalf("before any import: %v", err)
	}
	if err := importer.RefuseWhilePending(ctx, t.TempDir(), "hooks.db"); err != nil {
		t.Fatalf("no database: %v", err)
	}
	_, err := f.run(t, importer.NoSource{})
	refusedWith(t, err, importer.CodeNoImporter)
	if err := importer.RefuseWhilePending(ctx, f.data, "hooks.db"); !errors.Is(err, importer.ErrPending) {
		t.Fatalf("after a refusal: err %v, want ErrPending", err)
	}
	g := newFixture(t, 1)
	crash(t, g)
	if err := importer.RefuseWhilePending(ctx, g.data, "hooks.db"); !errors.Is(err, importer.ErrPending) {
		t.Fatalf("after a crash: err %v, want ErrPending", err)
	}
}

func TestImportStatusExemptWhilePending(t *testing.T) {
	f := newFixture(t, 1)
	_, err := f.run(t, importer.NoSource{})
	refusedWith(t, err, importer.CodeNoImporter)
	_ = f.db.Close()
	before := snapshot(t, f.data)
	present, err := importer.Status(context.Background(), f.data, "hooks.db")
	if err != nil || present {
		t.Fatalf("present %t, err %v; want no marker", present, err)
	}
	sameSnapshot(t, f.data, before)
}

func TestCheckOnlyPrintsProblemsByIDAndWritesNoKitDatabase(t *testing.T) {
	f := newFixture(t, 2)
	data := t.TempDir()
	s := importer.Settings{DataDir: data, From: f.from, File: "legacy.db"}
	var out strings.Builder
	err := importer.CheckOnly(context.Background(), s, noteSource{problems: []importer.Problem{{Code: "unmapped", ID: "note-1"}}}, &out)
	refusedWith(t, err, importer.CodeCheckFailed)
	if out.String() != "source sqlite_master_sha256 notes-v1\nproblems: 1\nunmapped note-1\n" {
		t.Fatalf("printed %q", out.String())
	}
	out.Reset()
	if err := importer.CheckOnly(context.Background(), s, noteSource{}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "source sqlite_master_sha256 notes-v1\nproblems: 0\n" {
		t.Fatalf("printed %q", out.String())
	}
	if entries, _ := os.ReadDir(data); len(entries) != 0 {
		t.Fatalf("--import-check left %v in DATA_DIR", entries)
	}
	err = importer.CheckOnly(context.Background(), s, importer.NoSource{}, io.Discard)
	refusedWith(t, err, importer.CodeNoImporter)
}
