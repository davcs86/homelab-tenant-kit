package scaffold

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	identityv1 "github.com/davcs86/homelab-tenant-kit/go/gen/tenantkit/identity/v1"
)

// RolesFile is the tenant's role set.
const RolesFile = "api/acl/roles.yaml"

// Notices returns advice that never fails check or upgrade: that RolesFile grants neither user-administration
// permission to any role, that a tenant with a directory source (sso, ldap) lacks keys of platform-tenant.yml the
// platform schema supports, and that files of the tenant open sheets with code of their own, call savedAs inside a
// submit function of their own or log an error's own text. An unreadable file is check's concern, not a notice.
func Notices(dir string) []string {
	roles, err := readRoles(dir)
	if err != nil {
		return nil
	}
	var out []string
	if !slices.ContainsFunc(slices.Collect(maps.Values(roles)), func(perms rolePermissions) bool {
		return slices.Contains(perms, identityv1.PermTenantkitUsersRead) || slices.Contains(perms, identityv1.PermTenantkitUsersManage)
	}) {
		out = append(out, RolesFile+" grants "+identityv1.PermTenantkitUsersRead+" and "+identityv1.PermTenantkitUsersManage+
			" to no role, so nobody can use user administration. To allow it,"+
			" add both to a role, for example:\n    admin: [<its permissions>, "+identityv1.PermTenantkitUsersRead+", "+
			identityv1.PermTenantkitUsersManage+"]")
	}
	if n := roleGroupNotice(dir, groupRoles(dir, roles)); n != "" {
		out = append(out, n)
	}
	if n := copiedSheetNotice(dir); n != "" {
		out = append(out, n)
	}
	if n := savedAsInsideNotice(dir); n != "" {
		out = append(out, n)
	}
	if n := errorTextNotice(dir); n != "" {
		out = append(out, n)
	}
	return out
}

// logsErrorText matches a log attribute that holds an error's own text, as the kit's service template wrote one.
var logsErrorText = regexp.MustCompile(`slog\.String\("\w+", [\w.]+\.Error\(\)\)`)

// errorTextNotice names the tenant's Go files that log an error's own text, which can quote a stored value.
func errorTextNotice(dir string) string {
	files := sources(dir, "api", func(name string) bool {
		return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
	}, logsErrorText.MatchString)
	if len(files) == 0 {
		return ""
	}
	return "these files log an error's own text, which can quote a person's name or another stored value. Log " +
		"kitstore.ErrorClass(err) in its place; .agents/tenantkit.md says why (\"No error's own text in a log\"):\n    " +
		strings.Join(files, "\n    ")
}

// copiedSheetNotice names the tenant's files that call preloadData, as the code did that the add-screen skill had a
// list copy for its own sheet before the package's DrawerHost did it.
func copiedSheetNotice(dir string) string {
	files := uiSources(dir, func(src string) bool { return strings.Contains(src, "preloadData(") })
	if len(files) == 0 {
		return ""
	}
	return "these files open or load a sheet with code of their own, which misses the fixes of the kit's package. Its " +
		"DrawerHost opens a list's form pages; .agents/tenantkit.md says what replaces a copy (\"A list's own " +
		"sheet\"):\n    " + strings.Join(files, "\n    ")
}

// savedAsInsideNotice names the tenant's files with a submit function that calls savedAs inside, without once around
// itself: the package then learns of an answer only if that function passes it on.
func savedAsInsideNotice(dir string) string {
	files := uiSources(dir, func(src string) bool { return !callsOnce.MatchString(src) && callsSavedAs(src) })
	if len(files) == 0 {
		return ""
	}
	return "these files call savedAs(...) inside a submit function of their own, which hides from the package when an " +
		"answer has been taken: the button can stay busy for a second longer. Put once(...) around that function; " +
		".agents/tenantkit.md says how (\"A submit function of your own\"):\n    " + strings.Join(files, "\n    ")
}

// callsOnce matches a call of the package's once, not of a method of that name.
var callsOnce = regexp.MustCompile(`(^|[^.\w])once\(`)

// callsSavedAs reports whether src calls what savedAs(...) returns.
func callsSavedAs(src string) bool {
	for {
		_, rest, found := strings.Cut(src, "savedAs(")
		if !found {
			return false
		}
		end, depth := 0, 1
		for ; end < len(rest) && depth > 0; end++ {
			switch rest[end] {
			case '(':
				depth++
			case ')':
				depth--
			}
		}
		if strings.HasPrefix(strings.TrimSpace(rest[end:]), "(") {
			return true
		}
		src = rest
	}
}

// uiSources are the .ts and .svelte files under ui/src whose content has what is asked, relative to dir.
func uiSources(dir string, has func(src string) bool) []string {
	return sources(dir, "ui/src", func(name string) bool {
		return slices.Contains([]string{".ts", ".svelte"}, filepath.Ext(name))
	}, has)
}

// sources are the files under root, a path in dir, whose name is wanted and whose content has what is asked, relative
// to dir.
func sources(dir, root string, wanted func(name string) bool, has func(src string) bool) []string {
	var files []string
	_ = filepath.WalkDir(filepath.Join(dir, filepath.FromSlash(root)), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !wanted(d.Name()) {
			return nil
		}
		if b, err := os.ReadFile(path); err == nil && has(string(b)) {
			if rel, err := filepath.Rel(dir, path); err == nil {
				files = append(files, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	return files
}

// grantOnlyRoles are the roles RolesFile's grant_only lists, sorted; none when it cannot be read.
func grantOnlyRoles(dir string) []string {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(RolesFile)))
	if err != nil {
		return nil
	}
	var f struct {
		GrantOnly map[string]any `yaml:"grant_only"`
	}
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	return slices.Sorted(maps.Keys(f.GrantOnly))
}

// groupRoles are the names of roles, sorted, but the grant-only ones: a directory group may give each of them.
func groupRoles(dir string, roles map[string]rolePermissions) []string {
	grantOnly := grantOnlyRoles(dir)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(roles)), func(r string) bool { return slices.Contains(grantOnly, r) })
}

// grantOnlyRoleProblems names each grant-only role platform-tenant.yml's roles lists: the platform would make it a
// directory group, and only a grant may give it (spec 2026-12-09 §6.9).
func grantOnlyRoleProblems(dir string) []string {
	grantOnly := grantOnlyRoles(dir)
	if len(grantOnly) == 0 {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil
	}
	var m struct {
		Roles []string `yaml:"roles"`
	}
	if yaml.Unmarshal(b, &m) != nil {
		return nil
	}
	var out []string
	for _, r := range m.Roles {
		if slices.Contains(grantOnly, r) {
			out = append(out, fmt.Sprintf("%s: roles lists %q, which %s makes grant-only: only a grant gives it, never a "+
				"directory group; remove it from roles", ManifestFile, r, RolesFile))
		}
	}
	return out
}

// rolePermissions are a role's permissions in either form RolesFile takes: the list, or the mapping that also has a
// description.
type rolePermissions []string

func (p *rolePermissions) UnmarshalYAML(n *yaml.Node) error {
	var f struct {
		Permissions []string `yaml:"permissions"`
	}
	if n.Kind != yaml.MappingNode {
		return n.Decode((*[]string)(p))
	}
	err := n.Decode(&f)
	*p = f.Permissions
	return err
}

func readRoles(dir string) (map[string]rolePermissions, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(RolesFile)))
	if err != nil {
		return nil, err
	}
	var f struct {
		Roles map[string]rolePermissions `yaml:"roles"`
	}
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	return f.Roles, nil
}

// roleNames are the roles RolesFile defines that a directory group may give, sorted: every role but a grant-only one.
func roleNames(dir string) ([]string, error) {
	roles, err := readRoles(dir)
	return groupRoles(dir, roles), err
}

// scopeNames are the scopes RolesFile declares, sorted.
func scopeNames(dir string) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(RolesFile)))
	if err != nil {
		return nil, err
	}
	var f struct {
		Scopes map[string][]string `yaml:"scopes"`
	}
	err = yaml.Unmarshal(b, &f)
	return slices.Sorted(maps.Keys(f.Scopes)), err
}

// retiredRoleProblems names each role RolesFile lists under both roles and retired_roles, which serve refuses.
func retiredRoleProblems(dir string) []string {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(RolesFile)))
	if err != nil {
		return nil
	}
	var f struct {
		Roles   map[string]any `yaml:"roles"`
		Retired []string       `yaml:"retired_roles"`
	}
	if yaml.Unmarshal(b, &f) != nil {
		return nil
	}
	var out []string
	for _, r := range f.Retired {
		if _, ok := f.Roles[r]; ok {
			out = append(out, fmt.Sprintf("%s: role %q is under both roles and retired_roles; remove it from one", RolesFile, r))
		}
	}
	return out
}

// roleGroupNotice names what a directory-source tenant's platform-tenant.yml lacks of the keys the platform schema
// supports: the top-level roles (each role of RolesFile) and groups: true on each OIDC client. Without them nobody
// holds a role.
func roleGroupNotice(dir string, roles []string) string {
	cfg, err := readConfig(dir)
	if err != nil || !cfg.hasDirectorySource() || !schemaHasRoles() {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return ""
	}
	var m struct {
		Roles []string         `yaml:"roles"`
		OIDC  []map[string]any `yaml:"oidc"`
	}
	if yaml.Unmarshal(b, &m) != nil {
		return ""
	}
	var lacks []string
	for _, r := range roles {
		if !slices.Contains(m.Roles, r) {
			lacks = append(lacks, "roles: "+r)
		}
	}
	for _, c := range m.OIDC {
		if schemaHasRoleGroups() && c["groups"] != true {
			lacks = append(lacks, fmt.Sprintf("groups: true on the oidc client %v", c["client"]))
		}
	}
	if len(lacks) == 0 {
		return ""
	}
	return ManifestFile + " lacks keys the platform needs to give people roles through its directory, so nobody " +
		"holds one and every sign-in through the provider or the directory is refused:\n    " + strings.Join(lacks, "\n    ")
}
