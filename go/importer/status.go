package importer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/davcs86/homelab-tenant-kit/go/store/sqlite"
)

// Status reports whether dataDir's kitFile holds the import marker: a row in tenantkit_import, which only a
// completed import writes. A missing file or table is no marker. It opens the file read-only and writes nothing.
func Status(ctx context.Context, dataDir, kitFile string) (present bool, err error) {
	return hasRow(ctx, dataDir, kitFile, "tenantkit_import")
}

// hasRow reports whether dataDir's kitFile has a row in table; a missing file or table has none. It opens the file
// read-only and writes nothing.
func hasRow(ctx context.Context, dataDir, kitFile, table string) (bool, error) {
	path := filepath.Join(dataDir, kitFile)
	db, err := sqlite.OpenReadOnly(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("importer: %w", err)
	}
	defer db.Close()
	var exists, row bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = $1)`, table).Scan(&exists); err != nil {
		return false, fmt.Errorf("importer: read %s: %w", path, err)
	}
	if !exists {
		return false, nil
	}
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM `+table+`)`).Scan(&row); err != nil {
		return false, fmt.Errorf("importer: read %s: %w", path, err)
	}
	return row, nil
}
