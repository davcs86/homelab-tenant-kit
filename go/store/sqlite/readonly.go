package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Without a WAL the file is complete and is read as immutable: no lock, journal, WAL or shared memory is touched.
// A WAL is read through its existing shared memory, opened read-only; one missing it is an error.
const (
	immutableParams = "mode=ro&immutable=1&_pragma=temp_store(MEMORY)"
	walParams       = "mode=ro&readonly_shm=1&_pragma=temp_store(MEMORY)"
)

// OpenReadOnly opens path for reading and never creates the file, its directory, a WAL or a writer. A missing file is
// an error matching fs.ErrNotExist. A process writing the file meanwhile can make a read fail, never succeed wrongly.
func OpenReadOnly(ctx context.Context, path string) (*sql.DB, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("sqlite: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("sqlite: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("sqlite: %s is not a regular file", path)
	}
	params := immutableParams
	// SQLite deletes the WAL of an empty file on open, so an empty file is read without it.
	if _, err := os.Stat(path + "-wal"); err == nil && info.Size() > 0 {
		params = walParams
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("sqlite: %w", err)
	}
	db, err := connect(ctx, path, params, 1)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open read-only: %w", err)
	}
	return db, nil
}
