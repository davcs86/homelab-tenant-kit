// Package directory keeps the kit's directory state (spec 2026-12-09 decision 20, decision 26, §6.8, §6.9): the
// pending role-loss cleanups and the runner that calls the tenant's role-loss hook a day after a loss the directory
// still confirms.
package directory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// Hook is the tenant's role-loss hook (api/internal/hooks.RoleLoss): called inside tx with the user's id and the role
// sets held before and after the loss. In a delayed run its error cannot refuse the loss; on disable it aborts it.
type Hook func(ctx context.Context, tx *sql.Tx, userID string, oldRoles, newRoles []string) error

const (
	// Delay is how long after the latest loss a cleanup falls due, and how long a run record is kept and counted.
	Delay = 24 * time.Hour
	// MaxFailures is the number of failed hook runs after which a record is held.
	MaxFailures = 3
)

// ErrNoCleanup is Apply's and Cancel's answer for a user with no pending record.
var ErrNoCleanup = errors.New("directory: the user has no pending cleanup")

// Record merges, inside tx, a loss at at into userID's one record: lost joins the roles lost since the first loss,
// held (the role set just before this loss) joins the old set, the record falls due Delay after at and its failures
// start again. A held record stays held; a run record gives way to the new loss. Nothing lost records nothing.
func Record(ctx context.Context, tx *sql.Tx, userID string, lost, held []string, at time.Time) error {
	if len(lost) == 0 {
		return nil
	}
	// The placeholder makes the row exist, and the no-op update locks it, so concurrent losses merge one at a time.
	if _, err := tx.ExecContext(ctx, `INSERT INTO tenantkit_role_cleanup (user_id, lost_roles, old_roles, due_at)
		VALUES ($1, '', '', $2) ON CONFLICT (user_id) DO NOTHING`, userID, at.Add(Delay).Unix()); err != nil {
		return fmt.Errorf("directory: record a cleanup: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tenantkit_role_cleanup SET user_id = user_id WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("directory: record a cleanup: %w", err)
	}
	var lostRoles, oldRoles string
	var isHeld bool
	var ran sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT lost_roles, old_roles, held, ran_at FROM tenantkit_role_cleanup WHERE user_id = $1`,
		userID).Scan(&lostRoles, &oldRoles, &isHeld, &ran); err != nil {
		return fmt.Errorf("directory: record a cleanup: %w", err)
	}
	if ran.Valid {
		lostRoles, oldRoles, isHeld = "", "", false
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tenantkit_role_cleanup
		SET lost_roles = $1, old_roles = $2, due_at = $3, failures = 0, held = $4, ran_at = NULL WHERE user_id = $5`,
		join(union(split(lostRoles), lost)), join(union(split(oldRoles), held)), at.Add(Delay).Unix(), isHeld, userID); err != nil {
		return fmt.Errorf("directory: record a cleanup: %w", err)
	}
	return nil
}

// Take deletes, inside tx, userID's pending record, run or not yet, and returns its old set when it had not run:
// disable and a last-identity unlink run the cleanup themselves (decision 26). A run record stays, for the cap's count.
func Take(ctx context.Context, tx *sql.Tx, userID string) ([]string, error) {
	var old string
	err := tx.QueryRowContext(ctx, `DELETE FROM tenantkit_role_cleanup WHERE user_id = $1 AND ran_at IS NULL RETURNING old_roles`,
		userID).Scan(&old)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("directory: take the pending cleanup: %w", err)
	}
	return split(old), nil
}

// Runner runs the due cleanups: one Pass a minute in serve's kit task, and the owner's commands.
type Runner struct {
	DB *store.DB
	// Resolve returns the role set the directory confirms for the user now, after a passing sanity probe (Fresh); an
	// error decides nothing, and the record waits for a later pass.
	Resolve func(ctx context.Context, userID string) ([]string, error)
	Hook    Hook
	Now     func() time.Time
	Log     *slog.Logger
}

// Outcome is what Apply did with a record.
type Outcome string

const (
	// Cancelled: the fresh role set holds every lost role again, and the record is deleted.
	Cancelled Outcome = "cancelled"
	// Ran: the hook ran and the record is kept, run, for a day.
	Ran Outcome = "ran"
)

// Run is serve's kit task: a Pass every interval until ctx ends. A failed pass is logged and the next one tries again.
func (r *Runner) Run(ctx context.Context, interval time.Duration) error {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		if err := r.Pass(ctx); err != nil && ctx.Err() == nil {
			r.Log.ErrorContext(ctx, "role cleanup: the pass failed", slog.String("error", store.ErrorClass(err)))
		}
	}
}

// Pass runs the cleanups due now (decision 26). A suspended runner does nothing and says so. When the records due
// within Delay, with those run in the last Delay, are more than the cap, the unrun ones are held and nothing runs. Each
// other due record is checked afresh: an answer the directory cannot give postpones it; a role set holding every lost
// role again cancels it; otherwise the hook runs with the old set and the confirmed one, and a failure is counted,
// holding the record at MaxFailures. Run records older than Delay are deleted.
func (r *Runner) Pass(ctx context.Context) error {
	if suspended, err := r.Suspended(ctx); err != nil {
		return err
	} else if suspended {
		r.Log.InfoContext(ctx, "role cleanup: the runner is suspended; nothing runs")
		return nil
	}
	now := r.Now()
	w := r.DB.Writer()
	if _, err := w.ExecContext(ctx, `DELETE FROM tenantkit_role_cleanup WHERE ran_at IS NOT NULL AND ran_at < $1`,
		now.Add(-Delay).Unix()); err != nil {
		return fmt.Errorf("directory: delete old run records: %w", err)
	}
	if held, err := r.capBatch(ctx, now); err != nil || held {
		return err
	}
	rows, err := r.DB.Reader().QueryContext(ctx, `SELECT user_id FROM tenantkit_role_cleanup
		WHERE held = FALSE AND ran_at IS NULL AND due_at <= $1 ORDER BY due_at, user_id`, now.Unix())
	if err != nil {
		return fmt.Errorf("directory: read due cleanups: %w", err)
	}
	due, err := strings1(rows)
	if err != nil {
		return fmt.Errorf("directory: read due cleanups: %w", err)
	}
	var postponed, cancelled, ran, failed, heldNow int
	for _, id := range due {
		if ctx.Err() != nil {
			break
		}
		out, err := r.run(ctx, id, now, false)
		var hookErr *hookError
		switch {
		case errors.As(err, &hookErr):
			failed++
			r.Log.WarnContext(ctx, "role cleanup: the role-loss hook failed; the record stays pending",
				slog.String("error", store.ErrorClass(hookErr.err)))
			h, ferr := r.fail(ctx, id)
			if ferr != nil {
				return ferr
			}
			if h {
				heldNow++
			}
		case errors.Is(err, errUnanswered):
			postponed++
		case errors.Is(err, ErrNoCleanup):
			// Deleted since the read, by a disable or the owner.
		case err != nil:
			return err
		case out == Cancelled:
			cancelled++
		case out == Ran:
			ran++
		}
	}
	if postponed+cancelled+ran+failed > 0 {
		r.Log.InfoContext(ctx, "role cleanup: pass", slog.Int("ran", ran), slog.Int("cancelled", cancelled),
			slog.Int("postponed", postponed), slog.Int("failed", failed), slog.Int("held", heldNow))
	}
	return ctx.Err()
}

// OverCap reports whether losses are more than max(2, 10% of n), the cap on a pass (decision 20, decision 26, OQ-13).
func OverCap(losses, n int) bool { return losses > 2 && losses*10 > n }

// DirectoryUsers counts the enabled users with a non-local identity, the cap's n (OQ-13).
func DirectoryUsers(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (int, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM users u WHERE u.disabled = FALSE
		AND EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.issuer <> 'local')`).Scan(&n); err != nil {
		return 0, fmt.Errorf("directory: count directory users: %w", err)
	}
	return n, nil
}

// capBatch holds the batch when the records due within Delay and those run in the last Delay are over the cap.
func (r *Runner) capBatch(ctx context.Context, now time.Time) (held bool, err error) {
	tx, err := r.DB.Writer().BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("directory: %w", err)
	}
	defer func() {
		if err != nil || !held {
			_ = tx.Rollback()
		}
	}()
	var batch int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM tenantkit_role_cleanup
		WHERE (held = FALSE AND ran_at IS NULL AND due_at <= $1) OR (ran_at IS NOT NULL AND ran_at >= $2)`,
		now.Add(Delay).Unix(), now.Add(-Delay).Unix()).Scan(&batch); err != nil {
		return false, fmt.Errorf("directory: count the batch: %w", err)
	}
	n, err := DirectoryUsers(ctx, tx)
	if err != nil {
		return false, err
	}
	if !OverCap(batch, n) {
		return false, nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE tenantkit_role_cleanup SET held = TRUE
		WHERE held = FALSE AND ran_at IS NULL AND due_at <= $1`, now.Add(Delay).Unix())
	if err != nil {
		return false, fmt.Errorf("directory: hold the batch: %w", err)
	}
	count, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("directory: hold the batch: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("directory: hold the batch: %w", err)
	}
	r.Log.WarnContext(ctx, "role cleanup: more cleanups than the cap; the batch is held for the owner",
		slog.Int("held", int(count)), slog.Int("directory_users", n))
	return true, nil
}

// errUnanswered is a fresh check the directory could not answer: the record waits.
var errUnanswered = errors.New("directory: the directory did not answer")

// hookError is the tenant hook's own failure.
type hookError struct{ err error }

func (e *hookError) Error() string { return "directory: the role-loss hook failed: " + e.err.Error() }
func (e *hookError) Unwrap() error { return e.err }

// run checks userID's record afresh and cancels it or runs the hook. A pass (owner false) takes the record only while it
// is due and unheld, as it read it; the owner's Apply takes any unrun record.
func (r *Runner) run(ctx context.Context, userID string, now time.Time, owner bool) (Outcome, error) {
	lost, old, err := r.pending(ctx, userID, now, owner)
	if err != nil {
		return "", err
	}
	confirmed, err := r.Resolve(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errUnanswered, err)
	}
	if containsAll(confirmed, lost) {
		if _, err := r.DB.Writer().ExecContext(ctx, `DELETE FROM tenantkit_role_cleanup
			WHERE user_id = $1 AND ran_at IS NULL AND lost_roles = $2`, userID, join(lost)); err != nil {
			return "", fmt.Errorf("directory: cancel a cleanup: %w", err)
		}
		return Cancelled, nil
	}
	tx, err := r.DB.Writer().BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("directory: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Marked run first, and only as it was read: a loss recorded or a disable since then leaves it to a later pass.
	q := `UPDATE tenantkit_role_cleanup SET ran_at = $1 WHERE user_id = $2 AND ran_at IS NULL AND lost_roles = $3 AND old_roles = $4`
	args := []any{now.Unix(), userID, join(lost), join(old)}
	if !owner {
		q += ` AND held = FALSE AND due_at <= $1`
	}
	res, err := tx.ExecContext(ctx, q, args...)
	if err != nil {
		return "", fmt.Errorf("directory: run a cleanup: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return "", fmt.Errorf("directory: run a cleanup: %w", err)
	} else if n != 1 {
		return "", fmt.Errorf("%w: the record changed during the check", errUnanswered)
	}
	if r.Hook != nil {
		if err := r.Hook(ctx, tx, userID, old, confirmed); err != nil {
			return "", &hookError{err: err}
		}
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("directory: run a cleanup: %w", err)
	}
	return Ran, nil
}

// pending reads userID's unrun record: for a pass, only while it is due and unheld.
func (r *Runner) pending(ctx context.Context, userID string, now time.Time, owner bool) (lost, old []string, err error) {
	var l, o string
	var held bool
	var due int64
	err = r.DB.Reader().QueryRowContext(ctx, `SELECT lost_roles, old_roles, held, due_at FROM tenantkit_role_cleanup
		WHERE user_id = $1 AND ran_at IS NULL`, userID).Scan(&l, &o, &held, &due)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil, ErrNoCleanup
	case err != nil:
		return nil, nil, fmt.Errorf("directory: read a cleanup: %w", err)
	case !owner && (held || due > now.Unix()):
		return nil, nil, fmt.Errorf("%w: the record changed before the check", errUnanswered)
	}
	return split(l), split(o), nil
}

// fail counts a failed hook run on userID's record and holds it at MaxFailures.
func (r *Runner) fail(ctx context.Context, userID string) (held bool, err error) {
	err = r.DB.Writer().QueryRowContext(ctx, `UPDATE tenantkit_role_cleanup
		SET failures = failures + 1, held = (failures + 1 >= $1) WHERE user_id = $2 AND ran_at IS NULL RETURNING held`,
		MaxFailures, userID).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("directory: count a failed cleanup: %w", err)
	}
	return held, nil
}

// Apply is the owner's command for userID's unrun record, held or not, due or not: the fresh check runs as in a pass,
// and only the delay, the cap and a hold are skipped. An unanswered check or a failing hook changes nothing.
func (r *Runner) Apply(ctx context.Context, userID string) (Outcome, error) {
	return r.run(ctx, userID, r.Now(), true)
}

// Cancel is the owner's command deleting userID's unrun record without running the hook.
func (r *Runner) Cancel(ctx context.Context, userID string) error {
	res, err := r.DB.Writer().ExecContext(ctx, `DELETE FROM tenantkit_role_cleanup WHERE user_id = $1 AND ran_at IS NULL`, userID)
	if err != nil {
		return fmt.Errorf("directory: cancel a cleanup: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("directory: cancel a cleanup: %w", err)
	} else if n == 0 {
		return ErrNoCleanup
	}
	return nil
}

// Pending is one unrun record, as List shows it.
type Pending struct {
	UserID    string
	Lost, Old []string
	DueAt     time.Time
	Failures  int
	Held      bool
}

// List returns the unrun records, by due time.
func (r *Runner) List(ctx context.Context) ([]Pending, error) {
	rows, err := r.DB.Reader().QueryContext(ctx, `SELECT user_id, lost_roles, old_roles, due_at, failures, held
		FROM tenantkit_role_cleanup WHERE ran_at IS NULL ORDER BY due_at, user_id`)
	if err != nil {
		return nil, fmt.Errorf("directory: list cleanups: %w", err)
	}
	defer rows.Close()
	var out []Pending
	for rows.Next() {
		var p Pending
		var lost, old string
		var due int64
		if err := rows.Scan(&p.UserID, &lost, &old, &due, &p.Failures, &p.Held); err != nil {
			return nil, fmt.Errorf("directory: list cleanups: %w", err)
		}
		p.Lost, p.Old, p.DueAt = split(lost), split(old), time.Unix(due, 0)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("directory: list cleanups: %w", err)
	}
	return out, nil
}

// Suspend stops the runner until Resume, across restarts: the suspension is a row in the database (decision 26).
func (r *Runner) Suspend(ctx context.Context) error { return r.setSuspended(ctx, true) }

// Resume lets the runner run again.
func (r *Runner) Resume(ctx context.Context) error { return r.setSuspended(ctx, false) }

func (r *Runner) setSuspended(ctx context.Context, suspended bool) error {
	if _, err := r.DB.Writer().ExecContext(ctx, `INSERT INTO tenantkit_cleanup_runner (id, suspended, changed_at) VALUES (1, $1, $2)
		ON CONFLICT (id) DO UPDATE SET suspended = excluded.suspended, changed_at = excluded.changed_at`,
		suspended, r.Now().Unix()); err != nil {
		return fmt.Errorf("directory: suspend or resume the runner: %w", err)
	}
	return nil
}

// Suspended reports whether the runner is suspended.
func (r *Runner) Suspended(ctx context.Context) (bool, error) {
	var s bool
	err := r.DB.Reader().QueryRowContext(ctx, `SELECT suspended FROM tenantkit_cleanup_runner WHERE id = 1`).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("directory: read the runner's suspension: %w", err)
	}
	return s, nil
}

// strings1 reads a one-column result.
func strings1(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// A role set is stored sorted and space-separated; role names hold no space (acl's name pattern).
func split(s string) []string    { return strings.Fields(s) }
func join(roles []string) string { return strings.Join(roles, " ") }

// union is the sorted set of a and b.
func union(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}

// containsAll reports whether set holds every role of want.
func containsAll(set, want []string) bool {
	for _, w := range want {
		if !slices.Contains(set, w) {
			return false
		}
	}
	return true
}
