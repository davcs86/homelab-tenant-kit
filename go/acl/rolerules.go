package acl

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// GrantOnly is a grant_only entry of roles.yaml (spec 2026-12-09 §6.9): the role is given only by a grant, and only to a
// user holding one of Holders.
type GrantOnly struct {
	Holders []string `yaml:"holders"`
}

var (
	// ErrGrantOnly refuses to give a grant-only role other than by a grant: by assignment, at a user's creation, or
	// through a directory group.
	ErrGrantOnly = errors.New("acl: the role is grant-only: only a grant gives it")
	// ErrRoleConflict refuses a role set that roles.yaml's exclusive forbids (both roles of a pair), or a role that can
	// never hold grants (exclusive with every holder role) while its holder holds one.
	ErrRoleConflict = errors.New("acl: the roles conflict: roles.yaml's exclusive forbids holding them together, " +
		"or a role that can never hold grants meets a grant held")
)

// checkRoleRules refuses a grant_only or exclusive entry that names no role of f, a grant-only role without holders or
// holding itself, a holder that is grant-only, and an exclusive entry that is not two different roles that are not
// grant-only. It returns each grant-only role's holders.
func checkRoleRules(f rolesFile) (map[string][]string, error) {
	out := map[string][]string{}
	for role, g := range f.GrantOnly {
		if _, ok := f.Roles[role]; !ok {
			return nil, fmt.Errorf("grant_only: %q is not a role under roles", role)
		}
		if len(g.Holders) == 0 {
			return nil, fmt.Errorf("grant_only.%s: name the holder roles a grant of it may go to", role)
		}
		for _, h := range g.Holders {
			_, isRole := f.Roles[h]
			_, isGrantOnly := f.GrantOnly[h]
			switch {
			case !isRole:
				return nil, fmt.Errorf("grant_only.%s: holder %q is not a role under roles", role, h)
			case isGrantOnly:
				return nil, fmt.Errorf("grant_only.%s: holder %q is grant-only itself; a holder is held without a grant", role, h)
			}
		}
		out[role] = slices.Sorted(slices.Values(g.Holders))
	}
	for _, pair := range f.Exclusive {
		if len(pair) != 2 || pair[0] == pair[1] {
			return nil, fmt.Errorf("exclusive: %v must be two different roles", pair)
		}
		for _, r := range pair {
			if _, ok := f.Roles[r]; !ok {
				return nil, fmt.Errorf("exclusive: %q is not a role under roles", r)
			}
			if _, ok := out[r]; ok {
				return nil, fmt.Errorf("exclusive: %q is grant-only, never held but by a grant", r)
			}
		}
	}
	return out, nil
}

// IsGrantOnly reports whether roles.yaml's grant_only lists role.
func (rs RoleSet) IsGrantOnly(role string) bool {
	_, ok := rs.grantOnly[role]
	return ok
}

// isHolder reports whether role is a holder role of some grant-only role.
func (rs RoleSet) isHolder(role string) bool {
	for _, holders := range rs.grantOnly {
		if slices.Contains(holders, role) {
			return true
		}
	}
	return false
}

// exclusiveWith reports whether roles.yaml's exclusive pairs a and b.
func (rs RoleSet) exclusiveWith(a, b string) bool {
	for _, pair := range rs.exclusive {
		if pair[0] == a && pair[1] == b || pair[0] == b && pair[1] == a {
			return true
		}
	}
	return false
}

// neverGrants reports whether role can never hold grants: it is no holder role, and exclusive with every holder role,
// so whoever holds it holds no holder role that counts (spec 2026-12-09 §6.9; happybabytracker's admin).
func (rs RoleSet) neverGrants(role string) bool {
	if len(rs.grantOnly) == 0 || rs.isHolder(role) || rs.IsGrantOnly(role) {
		return false
	}
	for _, holders := range rs.grantOnly {
		for _, h := range holders {
			if !rs.exclusiveWith(role, h) {
				return false
			}
		}
	}
	return true
}

// exclusivePair reports whether roles hold both roles of an exclusive pair.
func (rs RoleSet) exclusivePair(roles []string) bool {
	for _, pair := range rs.exclusive {
		if slices.Contains(roles, pair[0]) && slices.Contains(roles, pair[1]) {
			return true
		}
	}
	return false
}

// Effective returns, in their order, the roles of roles that count (spec 2026-12-09 §6.9): never a grant-only role,
// and neither role of an exclusive pair roles holds both of. Without grant_only and exclusive it returns roles.
func (rs RoleSet) Effective(roles []string) []string {
	if len(rs.grantOnly) == 0 && len(rs.exclusive) == 0 {
		return roles
	}
	var out []string
	for _, r := range roles {
		if rs.IsGrantOnly(r) || slices.ContainsFunc(roles, func(o string) bool { return rs.exclusiveWith(r, o) }) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// CheckRoles refuses a role set a user would hold from its creation: ErrGrantOnly for a grant-only role,
// ErrRoleConflict for both roles of an exclusive pair. A new user holds no grant.
func (rs RoleSet) CheckRoles(roles []string) error {
	for _, r := range roles {
		if rs.IsGrantOnly(r) {
			return fmt.Errorf("%w: %q", ErrGrantOnly, r)
		}
	}
	if rs.exclusivePair(roles) {
		return ErrRoleConflict
	}
	return nil
}

// RowQuerier reads one row: a *sql.DB, or a *sql.Tx for a check inside the transaction that changes roles.
type RowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// holdsGrants reports whether userID holds any grant, of any role.
func holdsGrants(ctx context.Context, q RowQuerier, userID string) (bool, error) {
	var held bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM grants WHERE user_id = $1)`, userID).Scan(&held); err != nil {
		return false, fmt.Errorf("acl: read grants: %w", err)
	}
	return held, nil
}

// neverGrantsHeld reports whether roles hold a role that can never hold grants while userID holds one; it reads the
// grants only when roles hold such a role.
func (rs RoleSet) neverGrantsHeld(ctx context.Context, q RowQuerier, userID string, roles []string) (bool, error) {
	if !slices.ContainsFunc(roles, rs.neverGrants) {
		return false, nil
	}
	return holdsGrants(ctx, q, userID)
}

// HeldRoles is Effective of roles, the roles userID holds, without a role that can never hold grants while userID holds
// one: a principal counts as holding these (spec 2026-12-09 §6.9, decision 26).
func (rs RoleSet) HeldRoles(ctx context.Context, q RowQuerier, userID string, roles []string) ([]string, error) {
	eff := rs.Effective(roles)
	drop, err := rs.neverGrantsHeld(ctx, q, userID, eff)
	if err != nil || !drop {
		return eff, err
	}
	return slices.DeleteFunc(slices.Clone(eff), rs.neverGrants), nil
}

// Conflicted reports whether roles, held by userID, conflict: both roles of an exclusive pair, or a role that can never
// hold grants while userID holds one. Sign-in, role refresh and the import's pre-flight refuse such a person (spec
// 2026-12-09 §6.9).
func (rs RoleSet) Conflicted(ctx context.Context, q RowQuerier, userID string, roles []string) (bool, error) {
	if rs.exclusivePair(roles) {
		return true, nil
	}
	return rs.neverGrantsHeld(ctx, q, userID, roles)
}

// assignLock serialises Assign's read of the roles held and its insert, so two assignments of an exclusive pair cannot
// both pass.
const assignLock = "tenantkit.acl.assign"

// Assign gives a local user a role, as the package's Assign does, and refuses what roles.yaml forbids (spec 2026-12-09
// §6.9): ErrGrantOnly for a grant-only role, and ErrRoleConflict for the partner of an exclusive role the user holds,
// or a role that can never hold grants for a user holding one. A refusal writes nothing. Assigning a role the user holds
// is not an error.
func (rs RoleSet) Assign(ctx context.Context, db *store.DB, userID, role string) error {
	return inTx(ctx, db, func(tx *sql.Tx) error { return rs.AssignTx(ctx, db, tx, userID, role) })
}

// AssignTx is Assign inside tx, a write transaction of db, beside the caller's own writes; it holds the assignment lock
// until tx ends.
func (rs RoleSet) AssignTx(ctx context.Context, db *store.DB, tx *sql.Tx, userID, role string) error {
	if err := checkRole(ctx, tx, role); err != nil {
		return err
	}
	if rs.IsGrantOnly(role) {
		return fmt.Errorf("%w: %q", ErrGrantOnly, role)
	}
	if err := db.LockTx(ctx, tx, assignLock); err != nil {
		return err
	}
	var directory bool
	if err := tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM identities WHERE user_id = $1 AND issuer <> 'local')`, userID).Scan(&directory); err != nil {
		return fmt.Errorf("acl: read identities: %w", err)
	}
	if directory {
		return ErrDirectoryUser
	}
	held, err := UserRolesTx(ctx, tx, userID)
	if err != nil {
		return err
	}
	// Only a conflict this role makes is refused: one held from before the rules does not block another role.
	before, err := rs.Conflicted(ctx, tx, userID, held)
	if err != nil {
		return err
	}
	after, err := rs.Conflicted(ctx, tx, userID, append(held, role))
	if err != nil {
		return err
	}
	if after && !before {
		return fmt.Errorf("%w: %q", ErrRoleConflict, role)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO assignments (user_id, role) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, role); err != nil {
		return fmt.Errorf("acl: assign: %w", err)
	}
	return nil
}
