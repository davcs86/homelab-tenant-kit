package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	modernc "modernc.org/sqlite"
)

// ErrorClass names err for a log, in words that hold none of its text: database/sql, a driver and a tenant's hook can
// each quote a stored value there. It is what err's own Class method says, when it or an error it wraps has one (fixed
// words, never data); else how a context or a statement ended, the database's code, or the innermost error's Go type.
func ErrorClass(err error) string {
	var named interface {
		error
		Class() string
	}
	var lite *modernc.Error
	var state interface {
		error
		SQLState() string
	}
	switch {
	case errors.As(err, &named):
		return named.Class()
	case errors.Is(err, context.Canceled):
		return "context_canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context_deadline_exceeded"
	case errors.Is(err, sql.ErrNoRows):
		return "sql_no_rows"
	case errors.Is(err, sql.ErrTxDone):
		return "sql_tx_done"
	case errors.Is(err, sql.ErrConnDone):
		return "sql_conn_done"
	case errors.As(err, &lite):
		return fmt.Sprintf("sqlite_%d", lite.Code())
	case errors.As(err, &state):
		return "sqlstate_" + state.SQLState()
	}
	for {
		var next error
		switch e := err.(type) {
		case interface{ Unwrap() error }:
			next = e.Unwrap()
		case interface{ Unwrap() []error }:
			if all := e.Unwrap(); len(all) > 0 {
				next = all[0]
			}
		}
		if next == nil {
			return fmt.Sprintf("%T", err)
		}
		err = next
	}
}
