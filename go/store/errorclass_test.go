package store_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/store"
	"github.com/davcs86/homelab-tenant-kit/go/store/storetest"
)

// outage is an error that names its own kind.
type outage struct{ person string }

func (o outage) Error() string { return "the courier refused " + o.person }
func (outage) Class() string   { return "courier_refused" }

func TestErrorClassNamesTheKind(t *testing.T) {
	refused := outage{"newcomer"}
	for want, err := range map[string]error{
		"context_canceled":          fmt.Errorf("welcome newcomer: %w", context.Canceled),
		"context_deadline_exceeded": errors.Join(context.DeadlineExceeded, errors.New("newcomer")),
		"sql_no_rows":               fmt.Errorf("read newcomer: %w", sql.ErrNoRows),
		"sql_tx_done":               fmt.Errorf("welcome newcomer: %w", sql.ErrTxDone),
		"sql_conn_done":             fmt.Errorf("welcome newcomer: %w", sql.ErrConnDone),
		// An error that names its kind is taken at its word, whatever it wraps.
		"courier_refused":     fmt.Errorf("welcome newcomer: %w", refused),
		"*errors.errorString": fmt.Errorf("welcome newcomer: %w", errors.New("newcomer is unknown")),
		// Joined errors: the first one's.
		"*net.ParseError": fmt.Errorf("welcome: %w", errors.Join(&net.ParseError{Type: "address", Text: "newcomer"}, errors.New("newcomer"))),
	} {
		if got := store.ErrorClass(err); got != want {
			t.Errorf("%q: class %q, want %q", err, got, want)
		}
	}
}

// TestErrorClassHoldsNoValue: the errors in which a driver or database/sql quotes the value it was given.
func TestErrorClassHoldsNoValue(t *testing.T) {
	for driver, classes := range map[string]map[string]string{
		"sqlite":   {"no table": "sqlite_1", "taken": "sqlite_1555"},
		"postgres": {"no table": "sqlstate_42P01", "taken": "sqlstate_23505", "not a number": "sqlstate_22P02"},
	} {
		t.Run(driver, func(t *testing.T) {
			ctx := context.Background()
			db := storetest.Open(t, driver)
			run := func(q string, args ...any) error {
				_, err := db.Writer().ExecContext(ctx, q, args...)
				return err
			}
			if err := errors.Join(run(`CREATE TABLE people (name TEXT PRIMARY KEY)`), run(`INSERT INTO people VALUES ('newcomer')`)); err != nil {
				t.Fatal(err)
			}
			var n int
			errs := map[string]error{
				"no table": run(`DELETE FROM newcomer`),
				"taken":    run(`INSERT INTO people VALUES ('newcomer')`),
				"scan":     db.Reader().QueryRowContext(ctx, `SELECT name FROM people`).Scan(&n),
			}
			if driver == "postgres" {
				errs["not a number"] = run(`SELECT CAST(name AS BIGINT) FROM people`)
			}
			quoted := 0
			for name, err := range errs {
				if err == nil {
					t.Fatalf("%s: no error", name)
				}
				if strings.Contains(err.Error(), "newcomer") {
					quoted++
				}
				got := store.ErrorClass(err)
				if want, ok := classes[name]; ok && got != want {
					t.Errorf("%s: class %q, want %q", name, got, want)
				}
				if got == "" || strings.Contains(got, "newcomer") {
					t.Errorf("%s: class %q of %q", name, got, err)
				}
			}
			if quoted < 2 {
				t.Fatalf("%d of %d errors quote the value: this test proves nothing", quoted, len(errs))
			}
		})
	}
}

// TestErrorClassKeepsAConnectFailure: a server that cannot be reached is told apart from one that refuses.
func TestErrorClassKeepsAConnectFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := store.Open(ctx, store.Config{Driver: "postgres", DSN: "postgres://role-x:secret-x@127.0.0.1:1/db_x?sslmode=disable"})
	if err == nil {
		t.Fatal("port 1 answers")
	}
	if got, want := store.ErrorClass(err), "postgres: connect: the server is unreachable or refused the connection"; got != want {
		t.Fatalf("class %q, want %q", got, want)
	}
}
