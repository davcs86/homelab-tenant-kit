package directory

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/session"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// Refresher keeps directory users' roles to what the directory says (spec 2026-12-09 decision 20, §6.8): on session use
// (OnSessionUse, never capped) and in a periodic pass over every directory user (Pass, capped). Removing a person in
// the directory reaches their sessions within minutes; a directory that cannot answer keeps the last roles for Bound
// from the last successful check, then ends the sessions. No log line names a person: changes, holds and expiries are
// counts.
type Refresher struct {
	DB        *store.DB
	Directory Directory
	Now       func() time.Time
	Log       *slog.Logger
	// CacheTTL is how long an answer, or the directory's failure to give one, stands for session use (OQ-12).
	CacheTTL time.Duration
	// Bound is how long the last roles stand without a successful check (decision 20: 24 hours).
	Bound time.Duration

	mu    sync.Mutex
	cache map[string]cached
}

// Verdict is the directory's answer for one user: the roles it confirms, and Positive when it takes every role (an entry
// out of sso_people, out of the tenant's group or in no role group, or a once-resolved entry gone with a passing
// probe). At is when it was asked; Cached says it came from the cache.
type Verdict struct {
	Roles    []string
	Positive bool
	At       time.Time
	Cached   bool
	answer   answer
}

type cached struct {
	v   Verdict
	err error
}

// refreshLock serialises the refresher's writes, so two checks of one person apply one after the other.
const refreshLock = "tenantkit.directory.refresh"

// Check is the directory's answer for userID: from the cache when it is younger than CacheTTL and uncached is false,
// else asked now and cached. An error (the directory cannot answer, the answer is ambiguous, the person was never
// resolved and is not found, or an absence without a passing probe) decides nothing.
func (r *Refresher) Check(ctx context.Context, userID string, uncached bool) (Verdict, error) {
	if !uncached {
		r.mu.Lock()
		c, ok := r.cache[userID]
		r.mu.Unlock()
		if ok && r.Now().Sub(c.v.At) < r.CacheTTL {
			c.v.Cached = true
			return c.v, c.err
		}
	}
	return r.ask(ctx, userID, r.Directory.Probe)
}

// ask asks the directory for userID now, with probe as the sanity probe of this check or pass, and caches the outcome.
func (r *Refresher) ask(ctx context.Context, userID string, probe func(context.Context) error) (Verdict, error) {
	at := r.Now()
	persons, err := Persons(ctx, r.DB, userID)
	if err != nil {
		return Verdict{}, err
	}
	a, err := ask(ctx, r.Directory, persons, probe)
	v := Verdict{At: at, answer: a, Roles: a.roles()}
	v.Positive = err == nil && len(v.Roles) == 0
	if ctx.Err() == nil {
		r.mu.Lock()
		if r.cache == nil {
			r.cache = map[string]cached{}
		}
		r.cache[userID] = cached{v: v, err: err}
		r.mu.Unlock()
	}
	if err != nil {
		return Verdict{At: at}, err
	}
	return v, nil
}

// OnSessionUse is session.WithRoleCheck's check. A cached answer that takes no role stands; a loss, or a positive
// answer, is confirmed only by an uncached answer asked after the user's last sign-in. A confirmed change is applied at
// once and refuses the session, whose role set it changed. With no answer the last roles stand, until Bound past the
// last successful check ends the sessions.
func (r *Refresher) OnSessionUse(ctx context.Context, userID string, signedInAt time.Time) error {
	current, err := roleSet(ctx, r.DB, userID)
	if err != nil {
		return err
	}
	// A person whose roles conflict (roles.yaml's exclusive, or admin with a grant) is refused at refresh (spec
	// 2026-12-09 §6.9): they sign in again once the directory resolves it.
	if conflict, err := rules(r.Directory).Conflicted(ctx, r.DB.Reader(), userID, current); err != nil || conflict {
		return cmp.Or(err, session.ErrInvalid)
	}
	revokes := func(v Verdict) bool { return v.Positive || loses(current, v.Roles) }
	v, err := r.Check(ctx, userID, false)
	if err == nil && revokes(v) && (v.Cached || !after(v.At, signedInAt)) {
		v, err = r.Check(ctx, userID, true)
	}
	if err != nil {
		if past, err := r.pastBound(ctx, userID); err != nil || !past {
			return err
		}
		if _, err := r.expire(ctx, []string{userID}); err != nil {
			return err
		}
		r.Log.InfoContext(ctx, "directory: no successful check within the bound; the sessions ended", slog.Int("expired", 1))
		return session.ErrInvalid
	}
	if revokes(v) && !after(v.At, signedInAt) {
		return nil
	}
	if v.Cached && slices.Equal(current, v.Roles) {
		return nil
	}
	a, err := r.apply(ctx, userID, v, true)
	if err != nil {
		return err
	}
	if a.ended() {
		r.Log.InfoContext(ctx, "directory: a session's use found a role change; the sessions ended", slog.Int("changed", 1))
		return session.ErrInvalid
	}
	return nil
}

// Run is serve's kit task tenantkit-directory: a Pass every interval until ctx ends; a failed pass is logged.
func (r *Refresher) Run(ctx context.Context, interval time.Duration) error {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		if err := r.Pass(ctx); err != nil && ctx.Err() == nil {
			r.Log.ErrorContext(ctx, "directory: the pass failed", slog.String("error", store.ErrorClass(err)))
		}
	}
}

// Pass checks every enabled directory user, with one sanity probe for the pass. When the losses would be more than
// max(2, 10% of those users) (OQ-13), it revokes no one: the losers go to the hold table for the owner, get no
// successful check, and their count is logged; the others' answers are applied. Then the sessions of the people past
// Bound end. Disabled users are not checked.
func (r *Refresher) Pass(ctx context.Context) error {
	now := r.Now()
	ids, err := directoryUserIDs(ctx, r.DB)
	if err != nil {
		return err
	}
	var probed bool
	var probeErr error
	probe := func(ctx context.Context) error {
		if !probed {
			probeErr, probed = r.Directory.Probe(ctx), true
		}
		return probeErr
	}
	type result struct {
		id      string
		v       Verdict
		current []string
	}
	var answered []result
	var unavailable, unresolved int
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		v, err := r.ask(ctx, id, probe)
		switch {
		case errors.Is(err, ErrUnresolved):
			unresolved++
			continue
		case err != nil:
			unavailable++
			continue
		}
		current, err := roleSet(ctx, r.DB, id)
		if err != nil {
			return err
		}
		answered = append(answered, result{id, v, current})
	}
	var losers []string
	for _, a := range answered {
		if loses(a.current, a.v.Roles) {
			losers = append(losers, a.id)
		}
	}
	hold := OverCap(len(losers), len(ids))
	changed, conflicted := 0, 0
	for _, a := range answered {
		if hold && slices.Contains(losers, a.id) {
			continue
		}
		res, err := r.apply(ctx, a.id, a.v, true)
		if err != nil {
			return err
		}
		if res.changed {
			changed++
		}
		if res.conflicted {
			conflicted++
		}
	}
	if hold {
		if err := r.hold(ctx, losers, now); err != nil {
			return err
		}
		r.Log.WarnContext(ctx, "directory: the pass would revoke more people than the cap; it revoked no one and is held for the owner",
			slog.Int("held", len(losers)), slog.Int("directory_users", len(ids)))
	}
	expired, err := r.expireAll(ctx, now)
	if err != nil {
		return err
	}
	r.Log.InfoContext(ctx, "directory: pass", slog.Int("directory_users", len(ids)), slog.Int("checked", len(answered)),
		slog.Int("changed", changed), slog.Int("conflicted", conflicted), slog.Int("unavailable", unavailable),
		slog.Int("unresolved", unresolved), slog.Int("expired", expired))
	return nil
}

// applied is what apply did: the role set changed, or the roles the directory gives conflict (roles.yaml's exclusive, or
// a role that can never hold grants while the person holds one, spec 2026-12-09 §6.9).
type applied struct{ changed, conflicted bool }

// ended reports whether apply ended the person's sessions.
func (a applied) ended() bool { return a.changed || a.conflicted }

// apply records v for userID in one transaction (decision 20): a positive answer or a changed role set replaces the
// directory roles, ends the sessions (access tokens read their roles on each call, OQ-14) and, with losses set, records
// a cleanup of each lost role; the check counts as successful, the entry it resolved to and its user id are stored, and
// the person leaves the hold table. A conflict in the new roles ends the sessions only: it is no loss, so it records no
// cleanup (§6.8). A disabled user is left alone.
func (r *Refresher) apply(ctx context.Context, userID string, v Verdict, losses bool) (out applied, err error) {
	tx, err := r.DB.Writer().BeginTx(ctx, nil)
	if err != nil {
		return applied{}, fmt.Errorf("directory: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = r.DB.LockTx(ctx, tx, refreshLock); err != nil {
		return applied{}, err
	}
	var disabled bool
	switch err = tx.QueryRowContext(ctx, `SELECT disabled FROM users WHERE id = $1`, userID).Scan(&disabled); {
	case errors.Is(err, sql.ErrNoRows) || err == nil && disabled:
		err = nil
		return applied{}, tx.Rollback()
	case err != nil:
		return applied{}, fmt.Errorf("directory: read the user: %w", err)
	}
	current, err := acl.UserRolesTx(ctx, tx, userID)
	if err != nil {
		return applied{}, err
	}
	// Sorted here, whatever order the database's collation reads them in.
	slices.Sort(current)
	next := slices.Sorted(slices.Values(v.Roles))
	if out.conflicted, err = rules(r.Directory).Conflicted(ctx, tx, userID, next); err != nil {
		return applied{}, err
	}
	if out.changed = v.Positive || !slices.Equal(current, next); out.changed {
		if err = acl.SetDirectoryRoles(ctx, tx, userID, next); err != nil {
			return applied{}, err
		}
		if losses {
			if err = Record(ctx, tx, userID, without(current, next), current, v.At); err != nil {
				return applied{}, err
			}
		}
	}
	if out.ended() {
		if _, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID); err != nil {
			return applied{}, fmt.Errorf("directory: end the sessions: %w", err)
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE users SET checked_at = $1 WHERE id = $2`, v.At.Unix(), userID); err != nil {
		return applied{}, fmt.Errorf("directory: record the check: %w", err)
	}
	if a := v.answer; a.found {
		if _, err = tx.ExecContext(ctx, `UPDATE identities SET entry_uuid = $1, directory_user_id = $2
			WHERE user_id = $3 AND issuer = $4 AND subject = $5`, a.entry.EntryUUID, identity.FoldUsername(a.entry.UID),
			userID, a.identity.Issuer, a.identity.Subject); err != nil {
			return applied{}, fmt.Errorf("directory: record the resolution: %w", err)
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM tenantkit_directory_hold WHERE user_id = $1`, userID); err != nil {
		return applied{}, fmt.Errorf("directory: clear a hold: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return applied{}, fmt.Errorf("directory: %w", err)
	}
	return out, nil
}

// hold writes the people a held pass would have revoked to the hold table, keeping an earlier hold's time.
func (r *Refresher) hold(ctx context.Context, ids []string, at time.Time) (err error) {
	tx, err := r.DB.Writer().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("directory: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	for _, id := range ids {
		if _, err = tx.ExecContext(ctx, `INSERT INTO tenantkit_directory_hold (user_id, held_at) VALUES ($1, $2)
			ON CONFLICT (user_id) DO NOTHING`, id, at.Unix()); err != nil {
			return fmt.Errorf("directory: hold the pass: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("directory: hold the pass: %w", err)
	}
	return nil
}

// lastSuccess is the SQL time the bound counts from (decision 20): the last successful check, else the last sign-in,
// else the import marker's time ($1, 0 without a marker).
const lastSuccess = `COALESCE(u.checked_at, u.signed_in_at, $1)`

// pastBound reports whether userID's last successful check is older than Bound.
func (r *Refresher) pastBound(ctx context.Context, userID string) (bool, error) {
	imported, err := r.importedAt(ctx)
	if err != nil {
		return false, err
	}
	var past bool
	if err := r.DB.Reader().QueryRowContext(ctx, `SELECT `+lastSuccess+` < $2 FROM users u WHERE u.id = $3`,
		imported, r.Now().Add(-r.Bound).Unix(), userID).Scan(&past); err != nil {
		return false, fmt.Errorf("directory: read the last check: %w", err)
	}
	return past, nil
}

// expireAll ends the sessions of every enabled directory user past Bound and returns how many people had any. It
// changes no role and records no cleanup.
func (r *Refresher) expireAll(ctx context.Context, now time.Time) (int, error) {
	imported, err := r.importedAt(ctx)
	if err != nil {
		return 0, err
	}
	rows, err := r.DB.Reader().QueryContext(ctx, `SELECT u.id FROM users u WHERE u.disabled = FALSE
		AND EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.issuer <> 'local')
		AND EXISTS (SELECT 1 FROM sessions s WHERE s.user_id = u.id) AND `+lastSuccess+` < $2`,
		imported, now.Add(-r.Bound).Unix())
	if err != nil {
		return 0, fmt.Errorf("directory: read the people past the bound: %w", err)
	}
	ids, err := strings1(rows)
	if err != nil {
		return 0, fmt.Errorf("directory: read the people past the bound: %w", err)
	}
	return r.expire(ctx, ids)
}

// expire ends the sessions of ids and returns how many people had any.
func (r *Refresher) expire(ctx context.Context, ids []string) (n int, err error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := r.DB.Writer().BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("directory: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	for _, id := range ids {
		res, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = $1`, id)
		if err != nil {
			return 0, fmt.Errorf("directory: end the sessions: %w", err)
		}
		if k, err := res.RowsAffected(); err != nil {
			return 0, fmt.Errorf("directory: end the sessions: %w", err)
		} else if k > 0 {
			n++
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("directory: %w", err)
	}
	return n, nil
}

// importedAt is the import marker's time (Unix seconds), 0 without one; only a SQLite store holds an import.
func (r *Refresher) importedAt(ctx context.Context) (int64, error) {
	if r.DB.Dialect() != "sqlite" {
		return 0, nil
	}
	var table bool
	if err := r.DB.Reader().QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'tenantkit_import')`).Scan(&table); err != nil {
		return 0, fmt.Errorf("directory: read the import marker: %w", err)
	}
	if !table {
		return 0, nil
	}
	var at sql.NullInt64
	if err := r.DB.Reader().QueryRowContext(ctx, `SELECT max(imported_at) FROM tenantkit_import`).Scan(&at); err != nil {
		return 0, fmt.Errorf("directory: read the import marker: %w", err)
	}
	return at.Int64, nil
}

// directoryUserIDs lists the enabled users with a non-local identity, the pass's people and its n (OQ-13).
func directoryUserIDs(ctx context.Context, db *store.DB) ([]string, error) {
	rows, err := db.Reader().QueryContext(ctx, `SELECT u.id FROM users u WHERE u.disabled = FALSE
		AND EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.issuer <> 'local') ORDER BY u.id`)
	if err != nil {
		return nil, fmt.Errorf("directory: read directory users: %w", err)
	}
	ids, err := strings1(rows)
	if err != nil {
		return nil, fmt.Errorf("directory: read directory users: %w", err)
	}
	return ids, nil
}

// roleSet is userID's roles, sorted here whatever the database's collation.
func roleSet(ctx context.Context, db *store.DB, userID string) ([]string, error) {
	roles, err := acl.UserRoles(ctx, db, userID)
	slices.Sort(roles)
	return roles, err
}

// loses reports whether next lacks a role of current.
func loses(current, next []string) bool { return len(without(current, next)) > 0 }

// without is the roles of a not in b.
func without(a, b []string) []string {
	var out []string
	for _, r := range a {
		if !slices.Contains(b, r) {
			out = append(out, r)
		}
	}
	return out
}

// after reports whether an answer asked at at is newer than a sign-in at signedIn, to the second the sign-in is stored at.
func after(at, signedIn time.Time) bool { return at.Unix() > signedIn.Unix() }

// rules are roles.yaml's grant_only and exclusive as d, the directory's client, knows them (*ldap.Directory's RoleSet):
// with them a refresh, the rollback re-check and the cleanup's fresh check apply spec 2026-12-09 §6.9. A directory that
// does not say gives none, and every role set is as it was.
func rules(d Directory) acl.RoleSet {
	if r, ok := d.(interface{ RoleSet() acl.RoleSet }); ok {
		return r.RoleSet()
	}
	return acl.RoleSet{}
}
