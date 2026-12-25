package acl

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/davcs86/homelab-tenant-kit/go/principal"
)

// Names and permissions are rendered into SQL literals: these patterns keep quotes out.
var (
	namePattern       = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	permissionPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*:[a-z][a-z0-9_]*$`)
)

// RoleSet is a parsed roles.yaml: roles and scopes as permission sets, each service principal's permissions, and the
// permissions of each class of keyed service.
type RoleSet struct {
	roles map[string][]string
	// described is what a role allows, in one line, for the roles roles.yaml says it of.
	described map[string]string
	scopes    map[string][]string
	services  map[string][]string
	classes   map[string][]string
	retired   []string
	types     map[string]ResourceType
	// grantOnly is each grant-only role's holder roles; exclusive the pairs no one holds together (spec 2026-12-09 §6.9).
	grantOnly map[string][]string
	exclusive [][]string
}

// ResourceType is a resource_types entry of roles.yaml (spec 2026-12-09 §6.9).
type ResourceType struct {
	// DenyAsNotFound answers NotFound, not PermissionDenied, to a caller who could hold grants on the type but holds
	// none on the resource, and lets that caller's list of the type succeed empty.
	DenyAsNotFound bool `yaml:"deny_as_not_found"`
}

// roleEntry is an entry of roles: the role's permissions, or a mapping of them and one line on what the role allows.
type roleEntry struct {
	Description string   `yaml:"description"`
	Permissions []string `yaml:"permissions"`
}

// UnmarshalYAML reads either form. A node decoded by itself takes any key, so an unknown one is refused here.
func (r *roleEntry) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return n.Decode(&r.Permissions)
	}
	for i := 0; i < len(n.Content); i += 2 {
		if key := n.Content[i].Value; key != "description" && key != "permissions" {
			return fmt.Errorf("line %d: a role has a description and permissions, not %q", n.Content[i].Line, key)
		}
	}
	type mapping roleEntry
	return n.Decode((*mapping)(r))
}

type rolesFile struct {
	Roles    map[string]roleEntry `yaml:"roles"`
	Scopes   map[string][]string  `yaml:"scopes"`
	Services map[string][]string  `yaml:"services"`
	// ServiceClasses are the permissions of each class a service key (SERVICE_KEYS) names (spec 2026-12-09 §6.7); a
	// keyed service holds its class's, never a services entry's.
	ServiceClasses map[string][]string `yaml:"service_classes"`
	// Retired roles are deleted with their grants, assignments and directory roles; others still held are refused.
	Retired []string `yaml:"retired_roles"`
	// ResourceTypes are the resource types with their own denial rules, by the name methods give them.
	ResourceTypes map[string]ResourceType `yaml:"resource_types"`
	// GrantOnly are the roles only a grant gives, each to a user holding one of its holder roles.
	GrantOnly map[string]GrantOnly `yaml:"grant_only"`
	// Exclusive are the pairs of roles no one holds together: holding both is holding neither.
	Exclusive [][]string `yaml:"exclusive"`
}

// ErrRoleInUse is CheckDeletions' refusal: the role set drops a role that still has rows.
var ErrRoleInUse = errors.New("acl: roles.yaml drops a role still in use")

// LoadRoles reads path from fsys. It refuses unknown keys, an empty roles section, a malformed
// name or permission, a permission listed twice under one name, and a retired role still under roles. A scope
// with no permissions is accepted: it grants nothing, so AccessTokenService neither offers nor accepts it.
func LoadRoles(fsys fs.FS, path string) (RoleSet, error) {
	body, err := fs.ReadFile(fsys, path)
	if err != nil {
		return RoleSet{}, fmt.Errorf("roles: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(body))
	dec.KnownFields(true)
	var f rolesFile
	if err := dec.Decode(&f); err != nil {
		return RoleSet{}, fmt.Errorf("roles: %s: %w", path, err)
	}
	if len(f.Roles) == 0 {
		return RoleSet{}, fmt.Errorf("roles: %s declares no roles", path)
	}
	roles, described := map[string][]string{}, map[string]string{}
	for name, r := range f.Roles {
		roles[name] = r.Permissions
		if d := r.Description; d != "" {
			if strings.TrimSpace(d) != d || strings.ContainsAny(d, "\r\n") {
				return RoleSet{}, fmt.Errorf("roles: %s: roles.%s: the description must be one line, with no space around it", path, name)
			}
			described[name] = d
		}
	}
	for section, m := range map[string]map[string][]string{"roles": roles, "scopes": f.Scopes, "services": f.Services,
		"service_classes": f.ServiceClasses} {
		if err := check(section, m); err != nil {
			return RoleSet{}, fmt.Errorf("roles: %s: %w", path, err)
		}
	}
	if _, ok := f.ServiceClasses[principal.InternalService]; ok {
		return RoleSet{}, fmt.Errorf("roles: %s: service_classes: %q is the kit's own caller, not a class", path, principal.InternalService)
	}
	for _, name := range f.Retired {
		if !namePattern.MatchString(name) {
			return RoleSet{}, fmt.Errorf("roles: %s: retired_roles: name %q must match %s", path, name, namePattern)
		}
		if _, ok := f.Roles[name]; ok {
			return RoleSet{}, fmt.Errorf("roles: %s: role %q is under both roles and retired_roles; remove it from one", path, name)
		}
	}
	grantOnly, err := checkRoleRules(f)
	if err != nil {
		return RoleSet{}, fmt.Errorf("roles: %s: %w", path, err)
	}
	return RoleSet{roles: roles, described: described, scopes: f.Scopes, services: f.Services, classes: f.ServiceClasses, retired: f.Retired,
		types: f.ResourceTypes, grantOnly: grantOnly, exclusive: f.Exclusive}, nil
}

func check(section string, m map[string][]string) error {
	for name, perms := range m {
		if !namePattern.MatchString(name) {
			return fmt.Errorf("%s: name %q must match %s", section, name, namePattern)
		}
		seen := map[string]bool{}
		for _, p := range perms {
			if !permissionPattern.MatchString(p) {
				return fmt.Errorf("%s.%s: permission %q must match %s", section, name, p, permissionPattern)
			}
			if seen[p] {
				return fmt.Errorf("%s.%s: permission %q is listed twice", section, name, p)
			}
			seen[p] = true
		}
	}
	return nil
}

// HasScope reports whether roles.yaml declares the scope name.
func (rs RoleSet) HasScope(name string) bool {
	_, ok := rs.scopes[name]
	return ok
}

// Roles returns a copy of every role's permissions, each list sorted, by role name.
func (rs RoleSet) Roles() map[string][]string { return sortedCopy(rs.roles) }

// Description is what roles.yaml says the role allows, one line; empty where it says nothing.
func (rs RoleSet) Description(role string) string { return rs.described[role] }

// Retired returns a copy of the roles roles.yaml retires, sorted.
func (rs RoleSet) Retired() []string { return slices.Sorted(slices.Values(rs.retired)) }

// CheckDeletions, run in Migration's transaction before it, returns ErrRoleInUse naming each role in the roles table
// that the set drops without retiring and that has grants, assignments or directory roles; it names no user.
func (rs RoleSet) CheckDeletions(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT name FROM roles ORDER BY name`)
	if err != nil {
		return fmt.Errorf("acl: read roles: %w", err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			_ = rows.Close()
			return fmt.Errorf("acl: read roles: %w", err)
		}
		names = append(names, n)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("acl: read roles: %w", err)
	}
	var held []string
	for _, name := range names {
		if _, kept := rs.roles[name]; kept || slices.Contains(rs.retired, name) {
			continue
		}
		var counts []string
		total := 0
		for _, table := range []string{"grants", "assignments", "directory_roles"} {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM `+table+` WHERE role = $1`, name).Scan(&n); err != nil {
				return fmt.Errorf("acl: count %s: %w", table, err)
			}
			counts = append(counts, fmt.Sprintf("%s %d", table, n))
			total += n
		}
		if total > 0 {
			held = append(held, fmt.Sprintf("%q (%s)", name, strings.Join(counts, ", ")))
		}
	}
	if len(held) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s; keep it under roles, or list it under retired_roles to delete it with its rows",
		ErrRoleInUse, strings.Join(held, ", "))
}

// DeniesAsNotFound reports whether roles.yaml's resource_types marks resourceType deny_as_not_found.
func (rs RoleSet) DeniesAsNotFound(resourceType string) bool {
	return rs.types[resourceType].DenyAsNotFound
}

// couldHoldGrants reports whether a principal holding roles, the roles that count (Effective), could hold grants on a
// deny_as_not_found type: it holds a holder role of a grant-only role. Without grant_only every role may be given by a
// grant, so any role of the set will do.
func (rs RoleSet) couldHoldGrants(roles []string) bool {
	if len(rs.grantOnly) == 0 {
		return slices.ContainsFunc(roles, func(r string) bool {
			_, ok := rs.roles[r]
			return ok
		})
	}
	return slices.ContainsFunc(roles, rs.isHolder)
}

// MethodUse is the permission a method names and the resource type it names, if any.
type MethodUse struct {
	Permission, ResourceType string
}

// ResourceTypeProblems names, sorted, each role but a grant-only one that holds a permission a method of a
// deny_as_not_found type uses: only a grant may give one (spec 2026-12-09 §6.9).
func (rs RoleSet) ResourceTypeProblems(uses []MethodUse) []string {
	var out []string
	for _, role := range slices.Sorted(maps.Keys(rs.roles)) {
		if rs.IsGrantOnly(role) {
			continue
		}
		held := map[string][]string{} // type -> permissions
		for _, u := range uses {
			if rs.DeniesAsNotFound(u.ResourceType) && slices.Contains(rs.roles[role], u.Permission) &&
				!slices.Contains(held[u.ResourceType], u.Permission) {
				held[u.ResourceType] = append(held[u.ResourceType], u.Permission)
			}
		}
		for _, typ := range slices.Sorted(maps.Keys(held)) {
			slices.Sort(held[typ])
			out = append(out, fmt.Sprintf("role %q holds %s, which methods of resource type %q use; %s answers NotFound "+
				"for no grant (deny_as_not_found), so only a grant may give them", role, strings.Join(held[typ], ", "), typ, typ))
		}
	}
	return out
}

// Scopes returns a copy of every scope's permissions, each list sorted, by scope name.
func (rs RoleSet) Scopes() map[string][]string { return sortedCopy(rs.scopes) }

// ServiceClasses returns a copy of every service class's permissions, each list sorted, by class name.
func (rs RoleSet) ServiceClasses() map[string][]string { return sortedCopy(rs.classes) }

func sortedCopy(m map[string][]string) map[string][]string {
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = slices.Sorted(slices.Values(v))
	}
	return out
}

// GroupRoles returns, sorted and once each, the roles of the set that groups name as <prefix><role>; a group
// of another tenant, or naming no role of the set or a grant-only one, is ignored.
func (rs RoleSet) GroupRoles(prefix string, groups []string) []string {
	var roles []string
	for _, g := range groups {
		r, ok := strings.CutPrefix(g, prefix)
		if _, known := rs.roles[r]; ok && known && !rs.IsGrantOnly(r) && !slices.Contains(roles, r) {
			roles = append(roles, r)
		}
	}
	slices.Sort(roles)
	return roles
}

// Permissions returns, sorted, the permissions roles hold, narrowed to scopes when any are given.
func (rs RoleSet) Permissions(roles, scopes []string) []string {
	set := map[string]bool{}
	for _, r := range roles {
		for _, p := range rs.roles[r] {
			if len(scopes) == 0 || rs.scopesAllow(scopes, p) {
				set[p] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// scopesAllow reports whether the union of scopes' permissions holds permission.
func (rs RoleSet) scopesAllow(scopes []string, permission string) bool {
	for _, s := range scopes {
		if slices.Contains(rs.scopes[s], permission) {
			return true
		}
	}
	return false
}

func (rs RoleSet) serviceAllows(service, permission string) bool {
	return slices.Contains(rs.services[service], permission)
}

// HasServiceClasses reports whether roles.yaml declares service_classes, which makes SERVICE_KEYS required.
func (rs RoleSet) HasServiceClasses() bool { return len(rs.classes) > 0 }

// HasServiceClass reports whether roles.yaml declares the service class name.
func (rs RoleSet) HasServiceClass(name string) bool {
	_, ok := rs.classes[name]
	return ok
}

// ClassAllows reports whether the service class holds permission; an unknown class holds nothing.
func (rs RoleSet) ClassAllows(class, permission string) bool {
	return slices.Contains(rs.classes[class], permission)
}

// IsName reports whether name matches the pattern of role, scope, service and class names.
func IsName(name string) bool { return namePattern.MatchString(name) }

// NamePattern is the pattern IsName matches.
func NamePattern() string { return namePattern.String() }

// Migration renders SQL, the same for sqlite and postgres, that makes the roles and role_permissions tables
// equal to the role set. Re-running it is harmless; deleting a role also deletes its assignments and grants.
func (rs RoleSet) Migration(dialect string) string {
	if dialect != "sqlite" && dialect != "postgres" {
		panic(errors.New("acl: role migration for dialect " + dialect + " is not implemented"))
	}
	names := slices.Sorted(maps.Keys(rs.roles))
	var roleRows, permRows []string
	for _, r := range names {
		roleRows = append(roleRows, "("+quote(r)+")")
		perms := slices.Clone(rs.roles[r])
		slices.Sort(perms)
		for _, p := range perms {
			permRows = append(permRows, "("+quote(r)+", "+quote(p)+")")
		}
	}
	var b strings.Builder
	b.WriteString("-- tenantkit: generated from acl/roles.yaml, do not edit\n")
	fmt.Fprintf(&b, "INSERT INTO roles (name) VALUES\n\t%s\nON CONFLICT DO NOTHING;\n", strings.Join(roleRows, ",\n\t"))
	fmt.Fprintf(&b, "DELETE FROM roles WHERE name NOT IN (%s);\n", strings.Join(quoteAll(names), ", "))
	if len(permRows) == 0 {
		b.WriteString("DELETE FROM role_permissions;\n")
		return b.String()
	}
	fmt.Fprintf(&b, "DELETE FROM role_permissions WHERE (role, permission) NOT IN (VALUES\n\t%s);\n", strings.Join(permRows, ",\n\t"))
	fmt.Fprintf(&b, "INSERT INTO role_permissions (role, permission) VALUES\n\t%s\nON CONFLICT DO NOTHING;\n", strings.Join(permRows, ",\n\t"))
	return b.String()
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func quoteAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = quote(s)
	}
	return out
}
