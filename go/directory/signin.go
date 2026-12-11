package directory

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// SignIn is identity.RoleChange with tenantkit.yaml's directory: a sign-in, admitted or refused, that changes a holder's
// role set applies it as a refresh does (spec 2026-12-09 decision 20, §6.8). Inside tx it ends the person's sessions,
// since any change to the role set ends them (the admitted sign-in's own session starts after tx commits), and records
// the delayed cleanup of each role lost, the set held before being the old set, due Delay after the sign-in (decision
// 26). It logs nothing.
func SignIn(ctx context.Context, tx *sql.Tx, userID string, from, to []string, at time.Time) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("directory: end the sessions: %w", err)
	}
	return Record(ctx, tx, userID, without(from, to), from, at)
}
