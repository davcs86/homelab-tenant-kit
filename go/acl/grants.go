package acl

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/davcs86/homelab-tenant-kit/go/store"
)

var (
	// ErrNoTarget refuses a grant to a user who does not exist, who holds no holder role of a grant-only role, or whose
	// roles conflict (RoleSet.Conflicted, counting the grant). It is answered exactly as an unknown user is, so a refusal
	// never tells the caller what the target holds (spec 2026-12-09 §6.9).
	ErrNoTarget = errors.New("acl: no such user")
	// ErrOneRolePerResource refuses a second role on one resource for one user, under tenantkit.yaml's
	// acl.one_role_per_resource (spec 2026-12-09 §6.9).
	ErrOneRolePerResource = errors.New("acl: the user holds another role on this resource; one role per resource")
)

// DirectoryBound is how long a directory user's last roles stand without a successful check (spec 2026-12-09 decision
// 20: 24 hours): ActiveHolders counts no one past it.
const DirectoryBound = 24 * time.Hour

// Grant gives a user a role on one resource, whatever the user's identity source, in its own transaction. It applies
// no roles.yaml rule: GrantTx, given the role set, also refuses what grant_only and exclusive forbid.
func Grant(ctx context.Context, db *store.DB, userID, resourceType, resourceID, role string) error {
	return inTx(ctx, db, func(tx *sql.Tx) error { return GrantTx(ctx, tx, RoleSet{}, userID, resourceType, resourceID, role) })
}

// Ungrant removes one grant in its own transaction; removing a grant that does not exist is not an error.
func Ungrant(ctx context.Context, db *store.DB, userID, resourceType, resourceID, role string) error {
	return inTx(ctx, db, func(tx *sql.Tx) error { return UngrantTx(ctx, tx, userID, resourceType, resourceID, role) })
}

// GrantTx gives userID role on resourceType's resourceID inside tx (spec 2026-12-09 §6.9). It refuses, with
// ErrNoTarget, a user who does not exist, one holding no holder role of role when roles makes it grant-only, and one
// whose roles conflict, a grant counted (both of an exclusive pair, or a role that can never hold grants); with
// ErrUnknownRole a role not in the roles table; and with ErrOneRolePerResource a second role on the resource under
// acl.one_role_per_resource. Holding the grant already is not an error.
func GrantTx(ctx context.Context, tx *sql.Tx, roles RoleSet, userID, resourceType, resourceID, role string) error {
	if resourceType == "" || resourceID == "" {
		return fmt.Errorf("acl: a grant needs a resource type and id")
	}
	if err := checkRole(ctx, tx, role); err != nil {
		return err
	}
	var known bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&known); err != nil {
		return fmt.Errorf("acl: read users: %w", err)
	}
	if !known {
		return ErrNoTarget
	}
	held, err := UserRolesTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	if !roles.canReceive(held, role) {
		return ErrNoTarget
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO grants (user_id, resource_type, resource_id, role)
		VALUES ($1, $2, $3, $4) ON CONFLICT (user_id, resource_type, resource_id, role) DO NOTHING`,
		userID, resourceType, resourceID, role); err != nil {
		if store.IsUniqueViolation(err) {
			return ErrOneRolePerResource
		}
		return fmt.Errorf("acl: grant: %w", err)
	}
	return nil
}

// canReceive reports whether a user holding held may receive a grant of role: no conflict once they hold a grant, and,
// for a grant-only role, one of its holder roles among the roles that count.
func (rs RoleSet) canReceive(held []string, role string) bool {
	if rs.exclusivePair(held) || slices.ContainsFunc(held, rs.neverGrants) {
		return false
	}
	holders, ok := rs.grantOnly[role]
	if !ok {
		return true
	}
	eff := rs.Effective(held)
	return slices.ContainsFunc(holders, func(h string) bool { return slices.Contains(eff, h) })
}

// UngrantTx removes one grant inside tx; removing a grant that does not exist is not an error.
func UngrantTx(ctx context.Context, tx *sql.Tx, userID, resourceType, resourceID, role string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM grants
		WHERE user_id = $1 AND resource_type = $2 AND resource_id = $3 AND role = $4`, userID, resourceType, resourceID, role); err != nil {
		return fmt.Errorf("acl: ungrant: %w", err)
	}
	return nil
}

// ActiveHolders returns, sorted, the users holding role on resourceType's resourceID who count as holding it at now, read
// inside tx (spec 2026-12-09 §6.9, decision 20): enabled; holding, without a conflict (Conflicted), a holder role of
// role when roles makes it grant-only; and, for a user with a single sign-on or directory identity, within
// DirectoryBound of their last successful directory check, else their last sign-in (identity.RecordSignIn), else the
// import, as the directory's refresh counts it. A local user's assigned roles have no bound.
func ActiveHolders(ctx context.Context, tx *sql.Tx, roles RoleSet, resourceType, resourceID, role string, now time.Time) ([]string, error) {
	imported, err := importedAt(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT g.user_id FROM grants g JOIN users u ON u.id = g.user_id
		WHERE g.resource_type = $1 AND g.resource_id = $2 AND g.role = $3 AND u.disabled = FALSE
		AND (NOT EXISTS (SELECT 1 FROM identities i WHERE i.user_id = u.id AND i.issuer <> 'local')
			OR COALESCE(u.checked_at, u.signed_in_at, $4) >= $5)
		ORDER BY g.user_id`, resourceType, resourceID, role, imported, now.Add(-DirectoryBound).Unix())
	if err != nil {
		return nil, fmt.Errorf("acl: read grants: %w", err)
	}
	ids, err := column(rows)
	if err != nil {
		return nil, fmt.Errorf("acl: read grants: %w", err)
	}
	var out []string
	for _, id := range ids {
		held, err := UserRolesTx(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		conflict, err := roles.Conflicted(ctx, tx, id, held)
		if err != nil {
			return nil, err
		}
		if conflict {
			continue
		}
		if holders, ok := roles.grantOnly[role]; ok {
			eff := roles.Effective(held)
			if !slices.ContainsFunc(holders, func(h string) bool { return slices.Contains(eff, h) }) {
				continue
			}
		}
		out = append(out, id)
	}
	return out, nil
}

// importedAt is the import marker's time (Unix seconds), 0 without one, read inside tx as the directory's refresh reads
// it. Only a SQLite store holds an import. to_regclass is PostgreSQL's: SQLite refuses the statement when it prepares
// it, before running anything, so tx is left as it was and the SQLite catalog is read instead.
func importedAt(ctx context.Context, tx *sql.Tx) (int64, error) {
	var table bool
	if err := tx.QueryRowContext(ctx, `SELECT to_regclass('tenantkit_import') IS NOT NULL`).Scan(&table); err != nil {
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'tenantkit_import')`).Scan(&table); err != nil {
			return 0, fmt.Errorf("acl: read the import marker: %w", err)
		}
	}
	if !table {
		return 0, nil
	}
	var at sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT max(imported_at) FROM tenantkit_import`).Scan(&at); err != nil {
		return 0, fmt.Errorf("acl: read the import marker: %w", err)
	}
	return at.Int64, nil
}

// inTx runs change in one write transaction of db, committed only when change returns nil.
func inTx(ctx context.Context, db *store.DB, change func(*sql.Tx) error) (err error) {
	tx, err := db.Writer().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("acl: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	if err = change(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("acl: %w", err)
	}
	return nil
}
