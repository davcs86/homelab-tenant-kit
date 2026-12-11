// Package sqlite opens a SQLite file as one writer connection and a read-only pool.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"modernc.org/sqlite" // registers the "sqlite" database/sql driver
	sqlite3 "modernc.org/sqlite/lib"
)

const readers = 4

// Temp files stay in memory: the root filesystem may be read-only, only the file's directory is writable.
const (
	writerParams = "_busy_timeout=5000&_auto_vacuum=INCREMENTAL&_journal_mode=WAL&_foreign_keys=1&_txlock=immediate&_pragma=temp_store(MEMORY)"
	readerParams = "mode=ro&_busy_timeout=5000&_foreign_keys=1&_pragma=temp_store(MEMORY)"
)

// secureDeleteParam has the writer overwrite deleted content; readers never delete, so they do without it.
const secureDeleteParam = "&_pragma=secure_delete(ON)"

// Options are the settings a tenant may add to the kit's.
type Options struct {
	// SecureDelete overwrites deleted content with zeros (PRAGMA secure_delete), so a deleted row's bytes leave the
	// file, and the WAL once it is checkpointed, instead of lying in free space until the page is reused.
	SecureDelete bool
}

// Open creates path's directory (0700) and file (0600) if missing, and returns the writer and the reader pool.
func Open(ctx context.Context, path string) (writer, reader *sql.DB, err error) {
	return OpenWith(ctx, path, Options{})
}

// OpenWith is Open with opts.
func OpenWith(ctx context.Context, path string, opts Options) (writer, reader *sql.DB, err error) {
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, nil, fmt.Errorf("sqlite: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, nil, fmt.Errorf("sqlite: create data directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("sqlite: create database file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, nil, fmt.Errorf("sqlite: create database file: %w", err)
	}

	params := writerParams
	if opts.SecureDelete {
		params += secureDeleteParam
	}
	// The writer is pinged first: it switches the file to WAL, which a read-only connection cannot do.
	writer, err = connect(ctx, path, params, 1)
	if err != nil {
		return nil, nil, fmt.Errorf("sqlite: open writer: %w", err)
	}
	reader, err = connect(ctx, path, readerParams, readers)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("sqlite: open reader: %w", err), writer.Close())
	}
	return writer, reader, nil
}

func connect(ctx context.Context, path, params string, maxOpen int) (*sql.DB, error) {
	dsn := (&url.URL{Scheme: "file", Path: path, RawQuery: params}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxOpen)
	if err := db.PingContext(ctx); err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return db, nil
}

// IsUniqueViolation reports whether err is a unique or primary-key violation.
func IsUniqueViolation(err error) bool {
	var e *sqlite.Error
	return errors.As(err, &e) && (e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE || e.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}
