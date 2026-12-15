package directory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
)

// Rechecked counts what Recheck or ApplyHeld did: the people whose answer was applied, those of them whose roles
// changed, and those the directory decided nothing for (never resolved and not found, or identities resolving to
// different entries), who are left as they were.
type Rechecked struct {
	Checked, Changed, Undecided int
}

// Recheck is the owner's rollback re-check (spec 2026-12-09 §6.8): every enabled directory user past Bound (decision
// 20's 24-hour bound) or whose recorded roles conflict (roles.yaml's exclusive, or admin with a grant, §6.9) is checked
// against the directory now and its full answer applied, losses, gains and resolved conflicts alike, with no cap, each
// check recorded. The sanity probe must pass first. A directory that cannot answer, or a failing probe, is an error; the
// people applied before it stay applied.
func (r *Refresher) Recheck(ctx context.Context) (Rechecked, error) {
	if err := r.Directory.Probe(ctx); err != nil {
		return Rechecked{}, err
	}
	imported, err := r.importedAt(ctx)
	if err != nil {
		return Rechecked{}, err
	}
	rows, err := r.DB.Reader().QueryContext(ctx, `SELECT u.id FROM users u WHERE u.disabled = FALSE
		AND EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.issuer <> 'local') AND `+lastSuccess+` < $2
		ORDER BY u.id`, imported, r.Now().Add(-r.Bound).Unix())
	if err != nil {
		return Rechecked{}, fmt.Errorf("directory: read the people past the bound: %w", err)
	}
	ids, err := strings1(rows)
	if err != nil {
		return Rechecked{}, fmt.Errorf("directory: read the people past the bound: %w", err)
	}
	if ids, err = r.withConflicted(ctx, ids); err != nil {
		return Rechecked{}, err
	}
	out, err := r.recheck(ctx, ids)
	r.Log.InfoContext(ctx, "directory: recheck", slog.Int("checked", out.Checked), slog.Int("changed", out.Changed),
		slog.Int("undecided", out.Undecided))
	return out, err
}

// withConflicted adds to ids, sorted, every other enabled directory user whose recorded roles conflict.
func (r *Refresher) withConflicted(ctx context.Context, ids []string) ([]string, error) {
	rs := rules(r.Directory)
	all, err := directoryUserIDs(ctx, r.DB)
	if err != nil {
		return nil, err
	}
	for _, id := range all {
		if slices.Contains(ids, id) {
			continue
		}
		roles, err := roleSet(ctx, r.DB, id)
		if err != nil {
			return nil, err
		}
		conflict, err := rs.Conflicted(ctx, r.DB.Reader(), id, roles)
		if err != nil {
			return nil, err
		}
		if conflict {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// Held returns the user ids a held pass kept for the owner (the hold table), in order.
func (r *Refresher) Held(ctx context.Context) ([]string, error) {
	rows, err := r.DB.Reader().QueryContext(ctx, `SELECT user_id FROM tenantkit_directory_hold ORDER BY user_id`)
	if err != nil {
		return nil, fmt.Errorf("directory: read the held people: %w", err)
	}
	ids, err := strings1(rows)
	if err != nil {
		return nil, fmt.Errorf("directory: read the held people: %w", err)
	}
	return ids, nil
}

// ApplyHeld is the owner's command applying a held pass (decision 20): each held person is checked against the
// directory now, after a passing sanity probe, and the answer applied as a pass would, so only the losses still
// confirmed are applied, as ordinary losses with their cleanups; an applied person leaves the hold. A person since
// disabled or deleted leaves it with nothing applied; one the directory decides nothing for stays. A directory that
// cannot answer is an error, and the people not yet checked stay held.
func (r *Refresher) ApplyHeld(ctx context.Context) (Rechecked, error) {
	if err := r.Directory.Probe(ctx); err != nil {
		return Rechecked{}, err
	}
	if _, err := r.DB.Writer().ExecContext(ctx, `DELETE FROM tenantkit_directory_hold
		WHERE user_id NOT IN (SELECT id FROM users WHERE disabled = FALSE)`); err != nil {
		return Rechecked{}, fmt.Errorf("directory: clear the holds of disabled people: %w", err)
	}
	ids, err := r.Held(ctx)
	if err != nil {
		return Rechecked{}, err
	}
	out, err := r.recheck(ctx, ids)
	r.Log.InfoContext(ctx, "directory: held pass applied", slog.Int("checked", out.Checked), slog.Int("changed", out.Changed),
		slog.Int("undecided", out.Undecided))
	return out, err
}

// recheck asks the directory for each of ids, the probe having passed, and applies each answer with no cap.
func (r *Refresher) recheck(ctx context.Context, ids []string) (Rechecked, error) {
	passed := func(context.Context) error { return nil }
	var out Rechecked
	for _, id := range ids {
		v, err := r.ask(ctx, id, passed)
		switch {
		case errors.Is(err, ErrUnresolved), errors.Is(err, ErrIdentitiesDisagree), errors.Is(err, ErrNoDirectoryIdentity):
			out.Undecided++
			continue
		case err != nil:
			return out, err
		}
		a, err := r.apply(ctx, id, v, true)
		if err != nil {
			return out, err
		}
		out.Checked++
		if a.changed {
			out.Changed++
		}
	}
	return out, nil
}

// Reenable is the admin CLI's enable of a directory user (spec 2026-12-09 §6.8, OQ-19): the person is resolved first,
// uncached, and refused with identity.ErrNoRole unless the directory gives them a role, and with acl.ErrRoleConflict
// when the roles it gives conflict (§6.9); then enable enables them, and
// the answer is recorded as their roles and a successful check. No cleanup is recorded for a role they held before: the
// disable ran the cleanup of every role (decision 26). An answer the directory cannot give is an error, and enable is
// not called.
func (r *Refresher) Reenable(ctx context.Context, userID string, enable func(context.Context) error) error {
	v, err := r.Check(ctx, userID, true)
	if err != nil {
		return err
	}
	if len(v.Roles) == 0 {
		return identity.ErrNoRole
	}
	if conflict, err := rules(r.Directory).Conflicted(ctx, r.DB.Reader(), userID, v.Roles); err != nil || conflict {
		return cmp.Or(err, acl.ErrRoleConflict)
	}
	if err := enable(ctx); err != nil {
		return err
	}
	_, err = r.apply(ctx, userID, v, false)
	return err
}
