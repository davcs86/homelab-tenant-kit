package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/store/sqlite"
)

// Settings locate an import: DataDir is DATA_DIR, From is IMPORT_FROM, the source's directory, and File the source's
// file name there (IMPORT_FILE, else the kit's). An empty From means no import. Directory, when set, adds the directory
// pre-flight (DirectoryPreFlight) over the source's users: Run's before the marker, CheckOnly's after the source's
// checks; the source must then be a UserSource.
type Settings struct {
	DataDir, From, File string
	Directory           Directory
}

// SourceID is how a tenant's importer recognised its source: Kind is schema_version or sqlite_master_sha256.
type SourceID struct{ Kind, Value string }

// Problem is one finding by code and row id. Ids are printed on the terminal only, never logged.
type Problem struct{ Code, ID string }

// Counts are rows per table, as Check compared them.
type Counts map[string]int64

// Source is a tenant's importer, api/internal/legacy. A method returning a Refusal with a known code refuses with it.
type Source interface {
	// Identify accepts only the sources the importer was written for; an error refuses with source_unknown.
	Identify(ctx context.Context, src *sql.DB) (SourceID, error)
	// PreFlight lists what would stop an import; migrate --import-check prints it.
	PreFlight(ctx context.Context, src *sql.DB) ([]Problem, error)
	// Import writes the source's rows into the kit's database through tx.
	Import(ctx context.Context, tx *sql.Tx, src *sql.DB) error
	// Check compares what Import wrote with src; an error or a problem rolls the import back (check_failed).
	Check(ctx context.Context, tx *sql.Tx, src *sql.DB) (Counts, []Problem, error)
}

// Outcome is what Check found and, for a UserSource, the usernames the rename rule changes (decision 21): CheckOnly's
// would change, Run's were applied, set only once the import has committed.
type Outcome struct {
	Counts   Counts
	Problems []Problem
	Renames  Renames
}

// Print writes the counts by table, then each rename as "renamed: <legacy username> -> <kit username>" in the users'
// order, then the problems by id: for the terminal, never a log. A rename prints nothing of the user but the two
// names.
func (o Outcome) Print(w io.Writer) error {
	var b strings.Builder
	for _, table := range slices.Sorted(maps.Keys(o.Counts)) {
		fmt.Fprintf(&b, "rows %s: %d\n", table, o.Counts[table])
	}
	for _, r := range o.Renames {
		fmt.Fprintf(&b, "renamed: %s -> %s\n", r.From, r.To)
	}
	fmt.Fprintf(&b, "problems: %d\n", len(o.Problems))
	for _, p := range o.Problems {
		fmt.Fprintf(&b, "%s %s\n", p.Code, p.ID)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// ErrPending refuses admin and plain migrate while an import has started and written no marker.
var ErrPending = errors.New("importer: an import is pending in DATA_DIR and has written no marker; admin and migrate refuse until it has")

// The attempt row exists from an import's start until its marker: refusal is NULL while an attempt runs or after one
// left no outcome, and crashes counts those on the source identified.
const createAttempt = `CREATE TABLE IF NOT EXISTS tenantkit_import_attempt (
	id            INTEGER PRIMARY KEY CHECK (id = 1),
	attempts      INTEGER NOT NULL,
	crashes       INTEGER NOT NULL,
	refusal       TEXT,
	source_path   TEXT NOT NULL,
	source_size   INTEGER NOT NULL,
	source_sha256 TEXT NOT NULL,
	wal_size      INTEGER NOT NULL,
	wal_sha256    TEXT NOT NULL
) STRICT`

// The marker: the source's identity, its files' sizes and hashes, Check's counts (JSON) and the time (Unix seconds).
const createMarker = `CREATE TABLE tenantkit_import (
	source_kind   TEXT NOT NULL,
	source_value  TEXT NOT NULL,
	source_path   TEXT NOT NULL,
	source_size   INTEGER NOT NULL,
	source_sha256 TEXT NOT NULL,
	wal_size      INTEGER NOT NULL,
	wal_sha256    TEXT NOT NULL,
	counts        TEXT NOT NULL,
	imported_at   INTEGER NOT NULL
) STRICT`

// Run imports s's source into db, a migrated SQLite kit database, unless the marker is present; the caller holds the
// import lock. A *Refusal is logged in one line and leaves the process up; any other error stops it.
func Run(ctx context.Context, db *store.DB, s Settings, src Source, log *slog.Logger) (Outcome, error) {
	if err := os.RemoveAll(filepath.Join(s.DataDir, scratchDir)); err != nil {
		return Outcome{}, fmt.Errorf("importer: remove the scratch directory: %w", err)
	}
	if s.From == "" {
		return Outcome{}, nil
	}
	out, err := run(ctx, db, s, src, log)
	if r := (*Refusal)(nil); errors.As(err, &r) {
		attrs := []any{slog.String("reason", r.Code)}
		if r.Counts != nil {
			attrs = append(attrs, slog.Any("counts", r.Counts))
		}
		log.Error("import refused", attrs...)
	} else if err == nil && out.Counts != nil {
		log.Info("import complete: marker written", slog.Any("counts", out.Counts))
	}
	return out, err
}

func run(ctx context.Context, db *store.DB, s Settings, src Source, log *slog.Logger) (Outcome, error) {
	path := filepath.Join(s.From, s.File)
	marker, present, err := readMarker(ctx, db)
	if err != nil || present {
		return Outcome{}, errors.Join(err, unchanged(path, marker, present, log))
	}
	last, crashes, err := begin(ctx, db)
	if err != nil {
		return Outcome{}, err
	}
	out, err := attempt(ctx, db, s, path, src, last, crashes)
	if err != nil && ctx.Err() != nil {
		// Stopped, not refused: like a crash, it leaves no outcome.
		return out, fmt.Errorf("importer: stopped before an outcome: %w", ctx.Err())
	}
	if r := (*Refusal)(nil); errors.As(err, &r) {
		if _, e := db.Writer().ExecContext(ctx, `UPDATE tenantkit_import_attempt SET refusal = $1`, r.Code); e != nil {
			return out, errors.Join(err, fmt.Errorf("importer: record the refusal: %w", e))
		}
	}
	return out, err
}

// readMarker returns the marker's source files when the marker is present.
func readMarker(ctx context.Context, db *store.DB) (source, bool, error) {
	var m source
	var table bool
	r := db.Reader()
	if err := r.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'tenantkit_import')`).Scan(&table); err != nil || !table {
		return m, false, err
	}
	err := r.QueryRowContext(ctx, `SELECT source_path, source_size, source_sha256, wal_size, wal_sha256 FROM tenantkit_import`).
		Scan(&m.Path, &m.Size, &m.SHA256, &m.WALSize, &m.WALSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return m, false, nil
	}
	return m, err == nil, err
}

// unchanged, with the marker present, ignores a missing source and refuses one that differs from the marker's.
func unchanged(path string, marker source, present bool, log *slog.Logger) error {
	if !present {
		return nil
	}
	st, err := states(path)
	if err != nil {
		return err
	}
	if !st[0].exists {
		log.Info("import source is missing; the marker is present, so it is ignored")
		return nil
	}
	id, err := identify(path, "")
	if err != nil {
		return err
	}
	if id != marker {
		return &Refusal{Code: CodeSourceChanged}
	}
	return nil
}

// begin writes the attempt row and counts the attempt; one that left no outcome counts as a crash. A recorded
// refusal that is not retryable refuses again at once.
func begin(ctx context.Context, db *store.DB) (source, int, error) {
	w := db.Writer()
	if _, err := w.ExecContext(ctx, createAttempt); err != nil {
		return source{}, 0, fmt.Errorf("importer: %w", err)
	}
	var last source
	var crashes int
	var refused sql.NullString
	err := w.QueryRowContext(ctx, `SELECT crashes, refusal, source_path, source_size, source_sha256, wal_size, wal_sha256 FROM tenantkit_import_attempt`).
		Scan(&crashes, &refused, &last.Path, &last.Size, &last.SHA256, &last.WALSize, &last.WALSHA256)
	switch r := (&Refusal{Code: refused.String}); {
	case errors.Is(err, sql.ErrNoRows):
		_, err = w.ExecContext(ctx, `INSERT INTO tenantkit_import_attempt VALUES (1, 1, 0, NULL, '', 0, '', 0, '')`)
		return last, 0, wrap(err)
	case err != nil:
		return last, 0, wrap(err)
	case refused.Valid && !r.Retryable():
		return last, 0, r
	case !refused.Valid:
		crashes++
	}
	_, err = w.ExecContext(ctx, `UPDATE tenantkit_import_attempt SET attempts = attempts + 1, crashes = $1, refusal = NULL`, crashes)
	return last, crashes, wrap(err)
}

func wrap(err error) error {
	if err != nil {
		return fmt.Errorf("importer: %w", err)
	}
	return nil
}

// attempt runs steps 2 to 5: room, copy, crash count, integrity and identity, then Import, Check and the marker.
func attempt(ctx context.Context, db *store.DB, s Settings, path string, src Source, last source, crashes int) (Outcome, error) {
	defer os.RemoveAll(filepath.Join(s.DataDir, scratchDir))
	copied, id, err := copyStep(s, path)
	if err != nil {
		return Outcome{}, err
	}
	if id != last {
		crashes = 0
	}
	if crashes >= 2 {
		return Outcome{}, &Refusal{Code: CodeCrashedTwice}
	}
	_, err = db.Writer().ExecContext(ctx, `UPDATE tenantkit_import_attempt SET crashes = $1, source_path = $2, source_size = $3, source_sha256 = $4, wal_size = $5, wal_sha256 = $6`,
		crashes, id.Path, id.Size, id.SHA256, id.WALSize, id.WALSHA256)
	if err != nil {
		return Outcome{}, wrap(err)
	}
	srcDB, sid, closeSrc, err := openCopy(ctx, copied, src)
	if err != nil {
		return Outcome{}, err
	}
	defer closeSrc()
	return commit(ctx, db, s, src, srcDB, sid, id)
}

// copyStep refuses a missing or empty source, or too little room for it, then copies it into the scratch directory.
func copyStep(s Settings, path string) (string, source, error) {
	st, err := states(path)
	if err != nil {
		return "", source{}, err
	}
	if !st[0].exists || st[0].size == 0 {
		return "", source{}, &Refusal{Code: CodeSourceMissing}
	}
	if err := roomFor(s.DataDir, st[0].size+st[1].size+st[2].size); err != nil {
		return "", source{}, err
	}
	return copySource(path, s.DataDir)
}

// openCopy opens the copy, checks its integrity, checkpoints its WAL and asks src to identify it. The returned
// database only reads.
func openCopy(ctx context.Context, path string, src Source) (*sql.DB, SourceID, func(), error) {
	w, r, err := sqlite.Open(ctx, path)
	if err != nil {
		return nil, SourceID{}, nil, &Refusal{Code: CodeIntegrity}
	}
	closeAll := func() { _ = r.Close(); _ = w.Close() }
	var result string
	if err := w.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil || result != "ok" {
		closeAll()
		return nil, SourceID{}, nil, &Refusal{Code: CodeIntegrity}
	}
	if _, err := w.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		closeAll()
		return nil, SourceID{}, nil, &Refusal{Code: CodeIntegrity}
	}
	sid, err := src.Identify(ctx, r)
	if err != nil {
		closeAll()
		return nil, SourceID{}, nil, refusal(err, CodeSourceUnknown)
	}
	return r, sid, closeAll, nil
}

// commit runs Import and Check in one transaction, then with s.Directory the directory pre-flight, and writes the
// marker, ending the attempt, only if all pass. Once committed, the outcome carries a UserSource's renames.
func commit(ctx context.Context, db *store.DB, s Settings, src Source, srcDB *sql.DB, sid SourceID, id source) (Outcome, error) {
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return Outcome{}, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := src.Import(ctx, tx, srcDB); err != nil {
		return Outcome{}, refusal(err, CodeCheckFailed)
	}
	counts, problems, err := src.Check(ctx, tx, srcDB)
	out := Outcome{Counts: counts, Problems: problems}
	if err != nil {
		return out, refusal(err, CodeCheckFailed)
	}
	if len(problems) > 0 {
		return out, &Refusal{Code: CodeCheckFailed}
	}
	renames, unresolved, err := sourceRenames(ctx, src, srcDB)
	if err != nil {
		return out, err
	}
	if len(unresolved) > 0 {
		out.Problems = unresolved
		return out, &Refusal{Code: CodeCheckFailed}
	}
	if s.Directory != nil {
		problems, err := directoryStep(ctx, tx, s.Directory, src, srcDB)
		out.Problems = problems
		if err != nil {
			return out, err
		}
	}
	if out.Counts == nil {
		out.Counts = Counts{}
	}
	b, err := json.Marshal(out.Counts)
	if err != nil {
		return out, wrap(err)
	}
	if _, err := tx.ExecContext(ctx, createMarker); err != nil {
		return out, wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tenantkit_import VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		sid.Kind, sid.Value, id.Path, id.Size, id.SHA256, id.WALSize, id.WALSHA256, string(b), time.Now().Unix()); err != nil {
		return out, wrap(err)
	}
	if _, err := tx.ExecContext(ctx, `DROP TABLE tenantkit_import_attempt`); err != nil {
		return out, wrap(err)
	}
	if err := tx.Commit(); err != nil {
		return out, wrap(err)
	}
	out.Renames = renames
	return out, nil
}

// sourceRenames are the renames the rename rule gives src's users when src is a UserSource, in the users' order: the
// rule ImportUsers applies and CheckUsers re-derives, over the users the directory pre-flight resolves. Names the rule
// cannot resolve are rename problems by user id. Any other Source has none.
func sourceRenames(ctx context.Context, src Source, srcDB *sql.DB) (Renames, []Problem, error) {
	us, ok := src.(UserSource)
	if !ok {
		return nil, nil, nil
	}
	users, err := us.Users(ctx, srcDB)
	if err != nil {
		return nil, nil, refusal(err, CodeCheckFailed)
	}
	_, renames, unresolved := rename(users)
	var problems []Problem
	for _, id := range unresolved {
		problems = append(problems, Problem{Code: "rename", ID: id})
	}
	return renames, problems, nil
}

// CheckOnly runs the import's checks without importing: room, copy, integrity and identity, then src's PreFlight and,
// for a UserSource, the rename rule over its users. It prints the source's identity, the renames the import would
// apply and the problems by id (a name the rule cannot resolve is a rename problem) to out, and refuses with
// check_failed when there is a problem.
func CheckOnly(ctx context.Context, s Settings, src Source, out io.Writer) error {
	defer os.RemoveAll(filepath.Join(s.DataDir, scratchDir))
	copied, _, err := copyStep(s, filepath.Join(s.From, s.File))
	if err != nil {
		return err
	}
	srcDB, sid, closeSrc, err := openCopy(ctx, copied, src)
	if err != nil {
		return err
	}
	defer closeSrc()
	problems, err := src.PreFlight(ctx, srcDB)
	if err != nil {
		return refusal(err, CodeCheckFailed)
	}
	renames, unresolved, err := sourceRenames(ctx, src, srcDB)
	if err != nil {
		return err
	}
	problems = append(problems, unresolved...)
	if _, err := fmt.Fprintf(out, "source %s %s\n", sid.Kind, sid.Value); err != nil {
		return err
	}
	if err := (Outcome{Problems: problems, Renames: renames}).Print(out); err != nil {
		return err
	}
	if len(problems) > 0 {
		return &Refusal{Code: CodeCheckFailed}
	}
	if s.Directory == nil {
		return nil
	}
	// migrate --import-check --directory: then the directory's checks, which write nothing.
	problems, err = directoryStep(ctx, nil, s.Directory, src, srcDB)
	var counts Counts
	if r := (*Refusal)(nil); errors.As(err, &r) {
		counts = r.Counts
	} else if err != nil {
		return err
	}
	if _, e := fmt.Fprintln(out, "directory pre-flight"); e != nil {
		return e
	}
	if e := (Outcome{Counts: counts, Problems: problems}).Print(out); e != nil {
		return e
	}
	return err
}

// RefuseWhilePending returns ErrPending while dataDir's kitFile holds an import's attempt row. It opens the file
// read-only and writes nothing.
func RefuseWhilePending(ctx context.Context, dataDir, kitFile string) error {
	pending, err := hasRow(ctx, dataDir, kitFile, "tenantkit_import_attempt")
	if err == nil && pending {
		err = ErrPending
	}
	return err
}
