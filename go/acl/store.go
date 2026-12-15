package acl

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/davcs86/homelab-tenant-kit/go/principal"
	"github.com/davcs86/homelab-tenant-kit/go/store"
)

// ErrUnknownRole is returned when a role is not in the roles table.
var ErrUnknownRole = errors.New("acl: unknown role")

// ErrDirectoryUser is returned when assigning a role to a user whose roles come from a directory.
var ErrDirectoryUser = errors.New("acl: the user has a directory identity; their roles come from directory groups")

// NewAuthorizer returns the Authorizer backed by the kit's tables and roles' scopes and services.
// It reads the tables on every call and caches nothing.
func NewAuthorizer(db *store.DB, roles RoleSet) Authorizer {
	return &dbAuthorizer{db: db, roles: roles}
}

type dbAuthorizer struct {
	db    *store.DB
	roles RoleSet
}

// Allow is true when one of p's roles has permission, or a grant on the resource gives p a role that has it.
// A service's permissions come from roles.yaml, its class's for a keyed service; a user's are narrowed by the
// principal's scopes, if any. Only the roles p holds count (HeldRoles), and a grant of a grant-only role counts only
// for a user holding one of its holder roles (spec 2026-12-09 §6.9).
func (a *dbAuthorizer) Allow(ctx context.Context, p principal.Principal, permission, resourceType, resourceID string) (bool, error) {
	switch {
	case p.Kind == principal.Service:
		return a.serviceAllows(p, permission), nil
	case p.Kind != principal.User || !a.inScope(p, permission):
		return false, nil
	}
	held, err := a.HeldRoles(ctx, p)
	if err != nil {
		return false, err
	}
	if ok, err := a.global(ctx, p.UserID, held, permission); ok || err != nil {
		return ok, err
	}
	if resourceType == "" || resourceID == "" {
		return false, nil
	}
	clause, args := a.grantRoles(held, p.UserID, resourceType, resourceID, permission)
	var ok bool
	err = a.db.Reader().QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM grants g
		JOIN role_permissions rp ON rp.role = g.role
		JOIN users u ON u.id = g.user_id
		WHERE g.user_id = $1 AND u.disabled = FALSE AND g.resource_type = $2 AND g.resource_id = $3 AND rp.permission = $4`+
		clause+`)`, args...).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("acl: read grants: %w", err)
	}
	return ok, nil
}

// Visible returns all=true when a role of p has permission, otherwise the ids where a grant gives it.
func (a *dbAuthorizer) Visible(ctx context.Context, p principal.Principal, permission, resourceType string) (bool, []string, error) {
	switch {
	case p.Kind == principal.Service:
		return a.serviceAllows(p, permission), nil, nil
	case p.Kind != principal.User || !a.inScope(p, permission):
		return false, nil, nil
	}
	held, err := a.HeldRoles(ctx, p)
	if err != nil {
		return false, nil, err
	}
	if ok, err := a.global(ctx, p.UserID, held, permission); ok || err != nil {
		return ok, nil, err
	}
	clause, args := a.grantRoles(held, p.UserID, resourceType, permission)
	rows, err := a.db.Reader().QueryContext(ctx, `SELECT DISTINCT g.resource_id FROM grants g
		JOIN role_permissions rp ON rp.role = g.role
		JOIN users u ON u.id = g.user_id
		WHERE g.user_id = $1 AND u.disabled = FALSE AND g.resource_type = $2 AND rp.permission = $3`+clause+`
		ORDER BY g.resource_id`, args...)
	if err != nil {
		return false, nil, fmt.Errorf("acl: read grants: %w", err)
	}
	ids, err := column(rows)
	if err != nil {
		return false, nil, fmt.Errorf("acl: read grants: %w", err)
	}
	return false, ids, nil
}

// HeldRoles implements RoleResolver.
func (a *dbAuthorizer) HeldRoles(ctx context.Context, p principal.Principal) ([]string, error) {
	return a.roles.HeldRoles(ctx, a.db.Reader(), p.UserID, p.Roles)
}

// grantRoles returns args followed by the roles whose grants count for a user holding held, and the clause on g.role
// that keeps to them: every role but a grant-only one whose holder roles held lacks. Without grant_only every grant
// counts, and the clause is empty.
func (a *dbAuthorizer) grantRoles(held []string, args ...any) (string, []any) {
	if len(a.roles.grantOnly) == 0 {
		return "", args
	}
	var params []string
	for _, r := range slices.Sorted(maps.Keys(a.roles.roles)) {
		if holders, ok := a.roles.grantOnly[r]; ok && !slices.ContainsFunc(holders, func(h string) bool { return slices.Contains(held, h) }) {
			continue
		}
		args = append(args, r)
		params = append(params, "$"+strconv.Itoa(len(args)))
	}
	if len(params) == 0 {
		return " AND FALSE", args
	}
	return " AND g.role IN (" + strings.Join(params, ", ") + ")", args
}

// NotFound implements NotFoundAuthorizer.
func (a *dbAuthorizer) NotFound(ctx context.Context, p principal.Principal, permission, resourceType, resourceID string) (bool, error) {
	if ok, err := a.couldHoldGrants(ctx, p, permission, resourceType); !ok || err != nil {
		return false, err
	}
	var held bool
	if err := a.db.Reader().QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM grants WHERE user_id = $1 AND resource_type = $2 AND resource_id = $3)`,
		p.UserID, resourceType, resourceID).Scan(&held); err != nil {
		return false, fmt.Errorf("acl: read grants: %w", err)
	}
	return !held, nil
}

// EmptyList implements NotFoundAuthorizer.
func (a *dbAuthorizer) EmptyList(ctx context.Context, p principal.Principal, permission, resourceType string) (bool, error) {
	return a.couldHoldGrants(ctx, p, permission, resourceType)
}

// couldHoldGrants reports whether resourceType is deny_as_not_found and p could hold grants on it: an enabled user,
// whose scopes, if any, cover permission, holding (HeldRoles) a holder role of a grant-only role, or, without
// grant_only, any role.
func (a *dbAuthorizer) couldHoldGrants(ctx context.Context, p principal.Principal, permission, resourceType string) (bool, error) {
	if !a.roles.DeniesAsNotFound(resourceType) || p.Kind != principal.User || !a.inScope(p, permission) {
		return false, nil
	}
	held, err := a.HeldRoles(ctx, p)
	if err != nil || !a.roles.couldHoldGrants(held) {
		return false, err
	}
	var enabled bool
	if err := a.db.Reader().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND disabled = FALSE)`,
		p.UserID).Scan(&enabled); err != nil {
		return false, fmt.Errorf("acl: read users: %w", err)
	}
	return enabled, nil
}

// serviceAllows is a service principal's permission: its class's when it has one (a keyed service), else its services
// entry's by name.
func (a *dbAuthorizer) serviceAllows(p principal.Principal, permission string) bool {
	if p.ServiceClass != "" {
		return a.roles.ClassAllows(p.ServiceClass, permission)
	}
	return a.roles.serviceAllows(p.Service, permission)
}

// inScope is true when p carries no scopes, or one of them covers permission.
func (a *dbAuthorizer) inScope(p principal.Principal, permission string) bool {
	return len(p.Scopes) == 0 || a.roles.scopesAllow(p.Scopes, permission)
}

// global reports whether userID is an enabled user and one of roles has permission.
func (a *dbAuthorizer) global(ctx context.Context, userID string, roles []string, permission string) (bool, error) {
	roleClause := "FALSE"
	args := []any{userID, permission}
	if len(roles) > 0 {
		params := make([]string, len(roles))
		for i, r := range roles {
			args = append(args, r)
			params[i] = "$" + strconv.Itoa(len(args))
		}
		roleClause = "rp.role IN (" + strings.Join(params, ", ") + ")"
	}
	var ok bool
	err := a.db.Reader().QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM users u, role_permissions rp
		WHERE u.id = $1 AND u.disabled = FALSE AND rp.permission = $2 AND `+roleClause+`)`, args...).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("acl: read role permissions: %w", err)
	}
	return ok, nil
}

// UserRoles returns a user's roles: a local user's assigned roles, or, for a user with a directory identity, the
// roles their groups mapped to at their last sign-in through the provider. The two never combine.
func UserRoles(ctx context.Context, db *store.DB, userID string) ([]string, error) {
	return userRoles(ctx, db.Reader(), userID)
}

// UserRolesTx is UserRoles read inside tx.
func UserRolesTx(ctx context.Context, tx *sql.Tx, userID string) ([]string, error) {
	return userRoles(ctx, tx, userID)
}

func userRoles(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, userID string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.role FROM assignments a
		WHERE a.user_id = $1 AND NOT EXISTS (`+directoryIdentity+`)
		UNION
		SELECT a.role FROM directory_roles a
		WHERE a.user_id = $1 AND EXISTS (`+directoryIdentity+`)
		ORDER BY 1`, userID)
	if err != nil {
		return nil, fmt.Errorf("acl: read roles: %w", err)
	}
	roles, err := column(rows)
	if err != nil {
		return nil, fmt.Errorf("acl: read roles: %w", err)
	}
	return roles, nil
}

// directoryIdentity is the subquery that finds a directory identity of the user a.user_id.
const directoryIdentity = `SELECT 1 FROM identities i WHERE i.user_id = a.user_id AND i.issuer <> 'local'`

// SetDirectoryRoles records, inside tx, the roles a directory user's groups map to now, replacing earlier ones.
func SetDirectoryRoles(ctx context.Context, tx *sql.Tx, userID string, roles []string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM directory_roles WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("acl: record directory roles: %w", err)
	}
	for _, r := range roles {
		if _, err := tx.ExecContext(ctx, `INSERT INTO directory_roles (user_id, role) VALUES ($1, $2)`, userID, r); err != nil {
			return fmt.Errorf("acl: record directory roles: %w", err)
		}
	}
	return nil
}

// Assign gives a local user a role; assigning a role the user holds is not an error. It applies no roles.yaml rule:
// RoleSet.Assign also refuses what grant_only and exclusive forbid.
func Assign(ctx context.Context, db *store.DB, userID, role string) error {
	return RoleSet{}.Assign(ctx, db, userID, role)
}

// CheckRole returns ErrUnknownRole unless role is in the roles table.
func CheckRole(ctx context.Context, db *store.DB, role string) error {
	return checkRole(ctx, db.Reader(), role)
}

func checkRole(ctx context.Context, q RowQuerier, role string) error {
	var ok bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE name = $1)`, role).Scan(&ok); err != nil {
		return fmt.Errorf("acl: read roles: %w", err)
	}
	if !ok {
		return fmt.Errorf("%w %q", ErrUnknownRole, role)
	}
	return nil
}

// column reads a one-column result into a slice and closes rows.
func column(rows *sql.Rows) ([]string, error) {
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
