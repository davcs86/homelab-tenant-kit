// Package importertest builds synthetic legacy SQLite files for import tests; never real data.
package importertest

import (
	"context"
	"fmt"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/store/sqlite"
)

// Legacy writes a database at path that the kit never wrote: a table notes holding rows synthetic rows, "note-<n>".
func Legacy(t testing.TB, path string, rows int) {
	t.Helper()
	w, r, err := sqlite.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(); _ = w.Close() }()
	if _, err := w.Exec(`CREATE TABLE notes (id INTEGER PRIMARY KEY, body TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for n := range rows {
		if _, err := w.Exec(`INSERT INTO notes (body) VALUES ($1)`, fmt.Sprintf("note-%d", n)); err != nil {
			t.Fatal(err)
		}
	}
}
