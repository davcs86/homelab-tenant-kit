// Package importer guards DATA_DIR against data the kit did not write, holds the import lock, runs the one-time
// import and reports whether its marker is present.
package importer

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/davcs86/homelab-tenant-kit/go/store/sqlite"
)

// ErrLegacyData refuses a start whose DATA_DIR holds a database the kit did not write. An error wrapping it names the
// file and never its contents.
var ErrLegacyData = errors.New("importer: DATA_DIR holds data the kit did not write; refusing to start")

// Guard refuses with ErrLegacyData when dataDir's kitFile has schema but no tenantkit_schema_version, or when
// importFile, if set and not kitFile, exists in dataDir. Both are file names; it reads nothing else and writes nothing.
func Guard(dataDir, kitFile, importFile string) error {
	if importFile != "" && importFile != kitFile {
		// Dot-names are the kit's own (the import lock and scratch directory), never a legacy file.
		if filepath.Base(importFile) != importFile || strings.HasPrefix(importFile, ".") {
			return errors.New("config: IMPORT_FILE must be a file name without a directory, not starting with a dot")
		}
		path := filepath.Join(dataDir, importFile)
		switch _, err := os.Lstat(path); {
		case err == nil:
			return fmt.Errorf("%w: %s is IMPORT_FILE, a legacy file; it belongs under IMPORT_FROM", ErrLegacyData, path)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("importer: %w", err)
		}
	}
	path := filepath.Join(dataDir, kitFile)
	db, err := sqlite.OpenReadOnly(context.Background(), path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("importer: %s cannot be read as a kit database: %w", path, err)
	}
	defer db.Close()
	var objects, versions int
	err = db.QueryRow(`SELECT count(*), count(*) FILTER (WHERE type = 'table' AND name = 'tenantkit_schema_version') FROM sqlite_schema`).Scan(&objects, &versions)
	if err != nil {
		return fmt.Errorf("importer: %s cannot be read as a kit database: %w", path, err)
	}
	if objects > 0 && versions == 0 {
		return fmt.Errorf("%w: %s has tables and no tenantkit_schema_version, so it is not the kit's database", ErrLegacyData, path)
	}
	return nil
}
