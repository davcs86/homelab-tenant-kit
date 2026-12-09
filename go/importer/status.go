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
	path := filepath.Join(dataDir, kitFile)
	db, err := sqlite.OpenReadOnly(ctx, path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("importer: %w", err)
	}
	defer db.Close()
	var table bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'tenantkit_import')`).Scan(&table); err != nil {
		return false, fmt.Errorf("importer: read %s: %w", path, err)
	}
	if !table {
		return false, nil
	}
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM tenantkit_import)`).Scan(&present); err != nil {
		return false, fmt.Errorf("importer: read %s: %w", path, err)
	}
	return present, nil
}
