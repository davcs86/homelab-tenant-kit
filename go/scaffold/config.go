// Package scaffold generates and maintains a tenant repository from its tenantkit.yaml.
package scaffold

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// ConfigFile is the answers file at the root of a tenant repository.
const ConfigFile = "tenantkit.yaml"

// Config is a parsed and validated tenantkit.yaml.
type Config struct {
	Kit         string   `yaml:"kit"`
	Name        string   `yaml:"name"`
	Repository  string   `yaml:"repository"`
	Module      string   `yaml:"module"`
	Image       Image    `yaml:"image"`
	Parts       []string `yaml:"parts"`
	Store       string   `yaml:"store"`
	Identity    []string `yaml:"identity"`
	ACL         ACL      `yaml:"acl"`
	ServiceAuth string   `yaml:"service_auth"`
	// ExternalAccounts decides what becomes of a person an external identity source vouches for who has
	// no user here: provision (the default) creates one, existing admits only users linked beforehand.
	ExternalAccounts string `yaml:"external_accounts"`
	Exposure         string `yaml:"exposure"`
	// Ports are the listeners' ports; zero means the default (APIPort, MCPPort, UIPort).
	Ports Ports `yaml:"ports"`
	// Listeners are the tenant's own listeners, name to port, which api/internal/listeners must return.
	Listeners map[string]int `yaml:"listeners"`
	MCP       MCPOptions     `yaml:"mcp"`
	// Backup false drops the SQLite backup entry from the manifest; unset means true. Refused with store postgres.
	Backup *bool `yaml:"backup"`
	// Bind names, per listener (api, mcp or a listeners name), the variable holding its bind address (spec 2026-12-09
	// §6.1, v1.3). Without an entry a listener binds all interfaces, as before v1.3.
	Bind map[string]BindEntry `yaml:"bind"`
	// StoreOptions are SQLite settings beyond the kit's defaults (spec 2026-12-09 G22); refused with store postgres.
	StoreOptions StoreOptions `yaml:"store_options"`
	// Audit says what a refused sign-in's audit line holds (spec 2026-12-09 §6.7, G14).
	Audit Audit `yaml:"audit"`
	// Directory re-reads directory users' roles from the platform's directory (spec 2026-12-09 §6.8, G16, decision 20).
	Directory Directory `yaml:"directory"`
	// UI switches the kit's generic screens (spec 2026-12-09 G23, decision 24); each needs the ui part.
	UI UI `yaml:"ui"`
	// AdminCLI switches verbs of the API's admin CLI (spec 2026-12-09 §8.3, v1.4).
	AdminCLI AdminCLI `yaml:"admin_cli"`
	// Sessions are the sessions' lifetimes (spec 2026-12-09 G17, §6.8, v1.4); unset, 12 hours and fixed, as before.
	Sessions Sessions `yaml:"sessions"`
	// CodegenDigest is the codegen image's digest at Kit, which tenantkit new and upgrade resolve and write; unset, the
	// image is named by its tag alone, as before.
	CodegenDigest string `yaml:"codegen_digest"`
}

// Sessions is sessions: ttl (12h unless set), sliding (false unless set) and touch_interval (1h unless set), and in
// roles a policy per role, each field it leaves out taking the top level's. A user's session lasts the shortest of
// their roles' policies, the top level standing for a role roles does not name; a sliding session's expiry moves on a
// use at most once per touch interval. Every role roles names must be one api/acl/roles.yaml defines (check).
type Sessions struct {
	TTL           time.Duration            `yaml:"ttl"`
	Sliding       bool                     `yaml:"sliding"`
	TouchInterval time.Duration            `yaml:"touch_interval"`
	Roles         map[string]SessionPolicy `yaml:"roles"`
}

// SessionPolicy is one sessions.roles entry; a field it leaves out takes the top level's.
type SessionPolicy struct {
	TTL           time.Duration `yaml:"ttl"`
	Sliding       *bool         `yaml:"sliding"`
	TouchInterval time.Duration `yaml:"touch_interval"`
}

// SessionLifetime is a policy with every field resolved, as the API's session manager takes it.
type SessionLifetime struct {
	TTL           time.Duration
	Sliding       bool
	TouchInterval time.Duration
}

// Defaults of sessions: v1.3.5's fixed 12 hours, and happybabytracker's hourly touch.
const (
	defaultSessionTTL    = 12 * time.Hour
	defaultTouchInterval = time.Hour
)

// SessionsSet reports whether tenantkit.yaml sets anything under sessions; unset, main.go renders as before v1.4.
func (c Config) SessionsSet() bool {
	s := c.Sessions
	return s.TTL != 0 || s.Sliding || s.TouchInterval != 0 || len(s.Roles) > 0
}

// SessionPolicies resolves sessions: the top level's policy and each role's.
func (c Config) SessionPolicies() (SessionLifetime, map[string]SessionLifetime) {
	s := c.Sessions
	def := SessionLifetime{TTL: cmp.Or(s.TTL, defaultSessionTTL), Sliding: s.Sliding, TouchInterval: cmp.Or(s.TouchInterval, defaultTouchInterval)}
	roles := map[string]SessionLifetime{}
	for name, r := range s.Roles {
		p := SessionLifetime{TTL: cmp.Or(r.TTL, def.TTL), Sliding: def.Sliding, TouchInterval: cmp.Or(r.TouchInterval, def.TouchInterval)}
		if r.Sliding != nil {
			p.Sliding = *r.Sliding
		}
		roles[name] = p
	}
	return def, roles
}

// sessionProblems refuses a lifetime or touch interval that is not positive whole seconds, and a sliding policy whose
// touch interval is not shorter than its lifetime.
func (c Config) sessionProblems() []error {
	var errs []error
	durations := func(key string, ttl, touch time.Duration) {
		for _, d := range []struct {
			key string
			v   time.Duration
		}{{key + ".ttl", ttl}, {key + ".touch_interval", touch}} {
			switch {
			case d.v < 0:
				errs = append(errs, fmt.Errorf("%s %v must be positive", d.key, d.v))
			case d.v%time.Second != 0:
				errs = append(errs, fmt.Errorf("%s %v must be whole seconds", d.key, d.v))
			}
		}
	}
	shorter := func(key string, p SessionLifetime) {
		if p.Sliding && p.TouchInterval >= p.TTL && p.TTL > 0 && p.TouchInterval > 0 {
			errs = append(errs, fmt.Errorf("%s.touch_interval %v must be shorter than %s.ttl %v", key, p.TouchInterval, key, p.TTL))
		}
	}
	durations("sessions", c.Sessions.TTL, c.Sessions.TouchInterval)
	def, roles := c.SessionPolicies()
	shorter("sessions", def)
	for _, name := range slices.Sorted(maps.Keys(c.Sessions.Roles)) {
		r := c.Sessions.Roles[name]
		durations("sessions.roles."+name, r.TTL, r.TouchInterval)
		shorter("sessions.roles."+name, roles[name])
	}
	return errs
}

// sessionRoleProblems names each role sessions.roles names that RolesFile does not define.
func (c Config) sessionRoleProblems(roles []string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(c.Sessions.Roles)) {
		if !slices.Contains(roles, name) {
			out = append(out, fmt.Sprintf("%s: sessions.roles names %q, which %s does not define", ConfigFile, name, RolesFile))
		}
	}
	return out
}

// goDuration spells d as a Go expression: whole hours, else whole minutes, else seconds.
func goDuration(d time.Duration) string {
	switch {
	case d%time.Hour == 0:
		return fmt.Sprintf("%d * time.Hour", d/time.Hour)
	case d%time.Minute == 0:
		return fmt.Sprintf("%d * time.Minute", d/time.Minute)
	}
	return fmt.Sprintf("%d * time.Second", d/time.Second)
}

// goPolicy spells p as the fields of a session.Policy literal, its lifetime as ttl.
func goPolicy(p SessionLifetime, ttl string) string {
	out := "TTL: " + ttl
	if p.Sliding {
		out += ", Sliding: true"
	}
	return out + ", TouchInterval: " + goDuration(p.TouchInterval)
}

// SessionTTLGo is main.go's sessionTTL: sessions.ttl, 12 hours unless set.
func (c Config) SessionTTLGo() string {
	def, _ := c.SessionPolicies()
	return goDuration(def.TTL)
}

// SessionPolicyGo is main.go's sessionPolicy, the top level of sessions.
func (c Config) SessionPolicyGo() string {
	def, _ := c.SessionPolicies()
	return "session.Policy{" + goPolicy(def, "sessionTTL") + "}"
}

// SessionRolePoliciesGo is main.go's sessionRolePolicies, sessions.roles by name.
func (c Config) SessionRolePoliciesGo() string {
	_, roles := c.SessionPolicies()
	var entries []string
	for _, name := range slices.Sorted(maps.Keys(roles)) {
		entries = append(entries, fmt.Sprintf("%q: {%s}", name, goPolicy(roles[name], goDuration(roles[name].TTL))))
	}
	return "map[string]session.Policy{" + strings.Join(entries, ", ") + "}"
}

// AdminCLI is admin_cli: unlink false makes `admin unlink` refuse, for a tenant that unlinks people only through its
// own path, which also removes what the tenant keeps for them; unset or true keeps the verb.
type AdminCLI struct {
	Unlink *bool `yaml:"unlink"`
}

// UnlinkOff reports whether admin_cli.unlink is false.
func (c Config) UnlinkOff() bool { return c.AdminCLI.Unlink != nil && !*c.AdminCLI.Unlink }

// UI is ui: user_screens (the users and roles screens, with their form pages) and token_screen (the access-token
// screen), each on unless set false. A screen that is off renders no route, navigation entry or end-to-end test; the
// API's RPCs and the admin CLI stay. public_paths (v1.4) are the tenant's paths an anonymous visitor reaches besides
// the kit's: an exact path, or a pattern ending in /* for every path below it. e2e_role (v1.4.2) is the role without
// user administration scripts/ui-e2e.sh gives the people its tests sign in: the member's, and the person's when no
// role manages users; unset, the first such role api/acl/roles.yaml lists. offline (v1.5, spec 2026-12-15 §1) adds the
// kit's service worker, the (offline) route group and the outbox's routes; it is set at tenantkit new only.
// product_name (v1.9.0) is the name people read on the kit's screens and in page titles, the tenant's unless set.
type UI struct {
	UserScreens *bool    `yaml:"user_screens"`
	TokenScreen *bool    `yaml:"token_screen"`
	PublicPaths []string `yaml:"public_paths"`
	E2ERole     string   `yaml:"e2e_role"`
	Offline     *bool    `yaml:"offline"`
	ProductName string   `yaml:"product_name"`
}

// ProductName is the name people read: ui.product_name, or the tenant's name.
func (c Config) ProductName() string { return cmp.Or(c.UI.ProductName, c.Name) }

// Offline reports whether ui.offline is true.
func (c Config) Offline() bool { return c.UI.Offline != nil && *c.UI.Offline }

// UserScreens reports whether the UI renders the users and roles screens: unless ui.user_screens is false.
func (c Config) UserScreens() bool { return c.UI.UserScreens == nil || *c.UI.UserScreens }

// TokenScreen reports whether the UI renders the access-token screen: unless ui.token_screen is false.
func (c Config) TokenScreen() bool { return c.UI.TokenScreen == nil || *c.UI.TokenScreen }

// Directory is directory: ldap builds the client of the platform's LDAP directory in every AUTH_MODE, separate from the
// ldap sign-in source, and asks the manifest for the directory.
type Directory struct {
	LDAP bool `yaml:"ldap"`
}

// Audit is audit: usernames is plain (the default: the username tried, quoted and bounded) or hashed (its keyed hash,
// keyed by the generated secret audit_key, and no username).
type Audit struct {
	Usernames string `yaml:"usernames"`
}

// Hashed reports whether audit lines hold a keyed hash of the username instead of the username.
func (a Audit) Hashed() bool { return a.Usernames == "hashed" }

// StoreOptions are store_options: secure_delete has SQLite overwrite deleted content instead of leaving it in free
// space until the page is reused.
type StoreOptions struct {
	SecureDelete bool `yaml:"secure_delete"`
}

// BindEntry is one of bind's entries: a variable name, or {env: <name>, when_unset: all | off}. While the variable is
// unset or empty the listener binds all interfaces, or with off (a tenant listener only) does not start. check requires
// the variable in the manifest's services.api.env unless when_unset is all.
type BindEntry struct {
	Env       string `yaml:"env"`
	WhenUnset string `yaml:"when_unset"`
}

// UnmarshalYAML reads a variable name or {env, when_unset}, refusing any other field.
func (b *BindEntry) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Decode(&b.Env)
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i].Value; k != "env" && k != "when_unset" {
				return fmt.Errorf("line %d: unknown bind field %q; use env and when_unset", n.Content[i].Line, k)
			}
		}
		type plain BindEntry
		return n.Decode((*plain)(b))
	}
	return fmt.Errorf("line %d: a bind entry is a variable name or {env, when_unset}", n.Line)
}

// MCPOptions configure the MCP listener; each needs the mcp part.
type MCPOptions struct {
	// MaxConnections caps the requests in flight on the MCP listener, /healthz included; 0 means no cap.
	MaxConnections int `yaml:"max_connections"`
	// AdvertisedScopes follow the kit's scopes in the protected-resource metadata and the 403 challenge; sso only.
	AdvertisedScopes []string `yaml:"advertised_scopes"`
	// Wire is connect (the default) or compat, the MCP Python SDK's wire; ServerName, compat's serverInfo name, goes
	// with compat only.
	Wire       string `yaml:"wire"`
	ServerName string `yaml:"server_name"`
}

// Ports sets the API's internal listener, the MCP listener and the UI's port.
type Ports struct {
	API int `yaml:"api"`
	MCP int `yaml:"mcp"`
	UI  int `yaml:"ui"`
}

// APIPort is the API's internal listener, 8080 unless ports.api sets it.
func (c Config) APIPort() int { return cmp.Or(c.Ports.API, 8080) }

// MCPPort is the API's MCP listener, the one the manifest routes, 8081 unless ports.mcp sets it.
func (c Config) MCPPort() int { return cmp.Or(c.Ports.MCP, 8081) }

// UIPort is the UI's port, in its image and in the manifest, 3000 unless ports.ui sets it.
func (c Config) UIPort() int { return cmp.Or(c.Ports.UI, 3000) }

// Image says where the tenant's images are pushed: <registry>/<name>-api and <registry>/<name>-ui, unless
// Repositories names an image's repository.
type Image struct {
	Registry     string            `yaml:"registry"`
	Repositories map[string]string `yaml:"repositories"`
}

// ImageRepository is the repository of the image key (api or ui): its image.repositories entry, else
// <registry>/<name>-<key>.
func (c Config) ImageRepository(key string) string {
	return cmp.Or(c.Image.Repositories[key], c.Image.Registry+"/"+c.Name+"-"+key)
}

// BacksUp reports whether the manifest declares the SQLite backup entry: unless backup is false.
func (c Config) BacksUp() bool { return c.Backup == nil || *c.Backup }

// ModulePath is the tenant's Go module path: module when given, otherwise repository.
func (c Config) ModulePath() string {
	if c.Module != "" {
		return c.Module
	}
	return c.Repository
}

// ACL holds the access-control choices. OneRolePerResource (v1.4) lets a user hold at most one role on a resource: the
// kit's migration stream kit_one_role_per_resource adds a unique index on grants (spec 2026-12-09 §6.9).
type ACL struct {
	ResourceGrants     bool `yaml:"resource_grants"`
	OneRolePerResource bool `yaml:"one_role_per_resource"`
}

// The values this kit version generates. Known values that are not available yet are refused by name.
var (
	AvailableStores          = []string{"sqlite", "postgres"}
	AvailableIdentitySources = []string{"local", "sso", "ldap"}

	plannedParts   []string
	plannedStores  []string
	plannedSources []string
	// directorySources take roles from directory groups <tenant>-<role>, so a role must be a valid group name.
	directorySources = []string{"sso", "ldap"}
	serviceAuths     = []string{"token"}
	mcpWires         = []string{"connect", "compat"}
	auditUsernames   = []string{"plain", "hashed"}
	exposures        = []string{"private", "public"}
	// ExternalAccountChoices are identity.ProvisionAccounts and identity.ExistingAccounts; a test holds them equal.
	ExternalAccountChoices = []string{"provision", "existing"}
	tenantName             = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)
	versionPattern         = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
	// A host and path only: a tag, digest or port would not fit the manifest's repository pattern.
	registryPattern   = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*(/[a-z0-9]+([._-][a-z0-9]+)*)*$`)
	repositoryPattern = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*\.[a-z]{2,}(/[A-Za-z0-9._-]+)+$`)
	modulePattern     = regexp.MustCompile(`^[A-Za-z0-9._~-]+(/[A-Za-z0-9._~-]+)*$`)
	// publicPath is a ui.public_paths entry: an absolute path of one or more segments of unreserved characters, and
	// for a pattern a last segment of *. It refuses / and /*, which would open every page.
	publicPath = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+(/\*)?$`)
	// roleName is a name acl accepts for a role of api/acl/roles.yaml (its namePattern); TestUIE2ERole holds them equal.
	roleName = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
	// scopeToken is RFC 6749's scope-token.
	scopeToken = regexp.MustCompile(`^[\x21\x23-\x5B\x5D-\x7E]+$`)
	// bindVariable is a bind entry's variable name.
	bindVariable = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,63}$`)
	// kitVariables are the variables the kit reads itself, which no bind entry may name: v1.3's SERVICE_KEYS and
	// AUDIT_KEY included, and only the MCP settings of the MCP_ variables, since the MCP listener's own bind variable
	// may be MCP_ADDR.
	kitVariables = []string{"DATA_DIR", "AUTH_MODE", "INTERNAL_API_TOKEN", "IMPORT_FROM", "IMPORT_FILE", "OIDC_ISSUER",
		"MCP_OAUTH_ISSUER", "MCP_OAUTH_RESOURCE", "MCP_ACCEPT_ACCESS_TOKENS", "SERVICE_KEYS", "AUDIT_KEY", "EXTERNAL_ACCOUNTS"}
	// kitVariablePrefixes start the directory's and the database's settings, all of them the kit's.
	kitVariablePrefixes = []string{"LDAP_", "DATABASE_"}
)

// groupsScope is mcp.GroupsScope, which every MCP token holds; a test holds them equal.
const groupsScope = "groups"

// maxTenantLength is the edge manifest's limit on a tenant name, and on a role name (its role pattern is tenantName).
const maxTenantLength = 32

const notAvailable = "is not available in this kit version"

// ParseConfig decodes tenantkit.yaml and refuses unknown keys and any choice this kit version cannot generate.
func ParseConfig(data []byte) (Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var c Config
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	if err := c.validate(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	return c, nil
}

func (c Config) validate() error {
	var errs []error
	if !versionPattern.MatchString(c.Kit) {
		errs = append(errs, fmt.Errorf("kit %q must be a version such as v1.4.0", c.Kit))
	}
	if c.CodegenDigest != "" && !digestPattern.MatchString(c.CodegenDigest) {
		errs = append(errs, fmt.Errorf("%s %q must be sha256: and 64 hexadecimal digits; tenantkit upgrade writes it", codegenDigestKey, c.CodegenDigest))
	}
	if !tenantName.MatchString(c.Name) || len(c.Name) > maxTenantLength {
		errs = append(errs, fmt.Errorf("name %q must match %s and be at most %d characters", c.Name, tenantName, maxTenantLength))
	} else if problem := edgeNameProblem(c.Name); problem != "" {
		errs = append(errs, errors.New(problem))
	}
	switch {
	case c.Repository == "":
		errs = append(errs, errors.New("repository is required, for example github.com/<owner>/<name>"))
	case !repositoryPattern.MatchString(c.Repository):
		errs = append(errs, fmt.Errorf("repository %q must be a host and path such as github.com/<owner>/<name>", c.Repository))
	}
	if c.Module != "" && !modulePattern.MatchString(c.Module) {
		errs = append(errs, fmt.Errorf("module %q is not a Go module path", c.Module))
	}
	switch {
	case c.Image.Registry == "":
		errs = append(errs, errors.New("image.registry is required, for example ghcr.io/<owner>"))
	case !registryPattern.MatchString(c.Image.Registry):
		errs = append(errs, fmt.Errorf("image.registry %q must be a registry path such as ghcr.io/<owner>, with no tag, digest or port", c.Image.Registry))
	}
	errs = append(errs, c.repositoryProblems()...)
	if !slices.Contains(c.Parts, "api") {
		errs = append(errs, errors.New("parts must contain api"))
	}
	errs = append(errs, choices("part", c.Parts, AvailableParts(), plannedParts)...)
	errs = append(errs, choices("store", []string{c.Store}, AvailableStores, plannedStores)...)
	if len(c.Identity) == 0 {
		errs = append(errs, errors.New("identity must name at least one source"))
	}
	errs = append(errs, choices("identity source", c.Identity, AvailableIdentitySources, plannedSources)...)
	switch {
	case c.ServiceAuth == "mtls":
		errs = append(errs, errors.New("service_auth mtls needs the home-VM manifest kind, which this kit version does not generate"))
	case !slices.Contains(serviceAuths, c.ServiceAuth):
		errs = append(errs, fmt.Errorf("unknown service_auth %q; use one of %v", c.ServiceAuth, serviceAuths))
	}
	if c.ExternalAccounts != "" && !slices.Contains(ExternalAccountChoices, c.ExternalAccounts) {
		errs = append(errs, fmt.Errorf("unknown external_accounts %q; use one of %v", c.ExternalAccounts, ExternalAccountChoices))
	}
	if !slices.Contains(exposures, c.Exposure) {
		errs = append(errs, fmt.Errorf("unknown exposure %q; use one of %v", c.Exposure, exposures))
	}
	errs = append(errs, c.portProblems()...)
	errs = append(errs, c.listenerProblems()...)
	errs = append(errs, c.bindProblems()...)
	switch {
	case c.MCP.MaxConnections < 0:
		errs = append(errs, fmt.Errorf("mcp.max_connections %d must be 0 (no cap) or more", c.MCP.MaxConnections))
	case c.MCP.MaxConnections > 0 && !slices.Contains(c.Parts, "mcp"):
		errs = append(errs, errors.New("mcp.max_connections is set but parts has no mcp"))
	}
	errs = append(errs, c.advertisedScopeProblems()...)
	errs = append(errs, c.wireProblems()...)
	if !c.BacksUp() && c.Store == "postgres" {
		errs = append(errs, errors.New("backup: false needs store sqlite: with postgres there is no backup entry to drop"))
	}
	if c.StoreOptions.SecureDelete && c.Store == "postgres" {
		errs = append(errs, errors.New("store_options.secure_delete needs store sqlite: postgres has no such setting"))
	}
	switch {
	case c.Audit.Usernames != "" && !slices.Contains(auditUsernames, c.Audit.Usernames):
		errs = append(errs, fmt.Errorf("unknown audit.usernames %q; use one of %v", c.Audit.Usernames, auditUsernames))
	case c.Audit.Hashed() && !c.hasSource("local") && !c.hasSource("ldap"):
		errs = append(errs, errors.New("audit.usernames hashed needs local or ldap among identity: only a password sign-in writes the audit line it hashes"))
	}
	for _, k := range []struct {
		key string
		set bool
	}{{"ui.user_screens", c.UI.UserScreens != nil}, {"ui.token_screen", c.UI.TokenScreen != nil}, {"ui.public_paths", c.UI.PublicPaths != nil}, {"ui.e2e_role", c.UI.E2ERole != ""}, {"ui.offline", c.UI.Offline != nil}, {"ui.product_name", c.UI.ProductName != ""}} {
		if k.set && !slices.Contains(c.Parts, "ui") {
			errs = append(errs, fmt.Errorf("%s is set but parts has no ui", k.key))
		}
	}
	errs = append(errs, c.publicPathProblems()...)
	if r := c.UI.E2ERole; r != "" && !roleName.MatchString(r) {
		errs = append(errs, fmt.Errorf("ui.e2e_role %q must be a role name of api/acl/roles.yaml, matching %s", r, roleName))
	}
	if p := c.UI.ProductName; p != strings.TrimSpace(p) || strings.ContainsFunc(p, unicode.IsControl) {
		errs = append(errs, fmt.Errorf("ui.product_name %q must be one line with no space at either end", p))
	}
	errs = append(errs, c.sessionProblems()...)
	switch {
	case c.Directory.LDAP && !c.hasDirectorySource():
		errs = append(errs, errors.New("directory.ldap needs sso or ldap among identity: roles are re-read from their groups"))
	case c.Directory.LDAP && slices.Contains(c.Parts, "mcp"):
		// An MCP principal takes its roles from its token's groups on every call (OQ-11).
		errs = append(errs, errors.New("directory.ldap with the mcp part "+notAvailable))
	}
	return errors.Join(errs...)
}

// publicPathProblems refuses a ui.public_paths entry that is not an absolute path of unreserved characters, with * only
// as a whole last segment, or that has a . or .. segment, which a URL never keeps; / and /* are not paths it accepts.
// A repeat is refused too.
func (c Config) publicPathProblems() []error {
	var errs []error
	for i, p := range c.UI.PublicPaths {
		dots := slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool { return s == "." || s == ".." })
		switch {
		case !publicPath.MatchString(p) || dots:
			errs = append(errs, fmt.Errorf("ui.public_paths %q must be a path such as /theme, or a pattern such as /invite/* for "+
				"every path below /invite/; not / or /*, and no . or .. segment", p))
		case slices.Contains(c.UI.PublicPaths[:i], p):
			errs = append(errs, fmt.Errorf("ui.public_paths %q is listed twice", p))
		}
	}
	return errs
}

// PublicPaths splits ui.public_paths into its exact paths and, for each pattern, the prefix it admits below: the
// pattern without its *.
func (c Config) PublicPaths() (exact, under []string) {
	for _, p := range c.UI.PublicPaths {
		if prefix, ok := strings.CutSuffix(p, "*"); ok {
			under = append(under, prefix)
		} else {
			exact = append(exact, p)
		}
	}
	return exact, under
}

// repositoryProblems refuses an image.repositories key other than api and ui, a key without its part, and a value
// that is not a registry path: a tag, digest or port would not fit the manifest's repository pattern.
func (c Config) repositoryProblems() []error {
	var errs []error
	for _, key := range slices.Sorted(maps.Keys(c.Image.Repositories)) {
		repo := c.Image.Repositories[key]
		switch {
		case key != "api" && key != "ui":
			errs = append(errs, fmt.Errorf("unknown image.repositories key %q; use api or ui", key))
		case !slices.Contains(c.Parts, key):
			errs = append(errs, fmt.Errorf("image.repositories.%s is set but parts has no %s", key, key))
		case !registryPattern.MatchString(repo):
			errs = append(errs, fmt.Errorf("image.repositories.%s %q must be a repository path such as ghcr.io/<owner>/<name>, with no tag, digest or port", key, repo))
		}
	}
	return errs
}

// wireProblems refuses an unknown mcp.wire, either key without the mcp part, and server_name without compat or
// compat without it.
func (c Config) wireProblems() []error {
	var errs []error
	if c.MCP.Wire != "" && !slices.Contains(mcpWires, c.MCP.Wire) {
		errs = append(errs, fmt.Errorf("unknown mcp.wire %q; use one of %v", c.MCP.Wire, mcpWires))
	}
	for _, k := range [][2]string{{"mcp.wire", c.MCP.Wire}, {"mcp.server_name", c.MCP.ServerName}} {
		if k[1] != "" && !slices.Contains(c.Parts, "mcp") {
			errs = append(errs, fmt.Errorf("%s is set but parts has no mcp", k[0]))
		}
	}
	switch {
	case c.MCP.Wire == "compat" && c.MCP.ServerName == "":
		errs = append(errs, errors.New("mcp.server_name is required with mcp.wire compat"))
	case c.MCP.Wire != "compat" && c.MCP.ServerName != "":
		errs = append(errs, errors.New("mcp.server_name is only for mcp.wire compat"))
	}
	return errs
}

// advertisedScopeProblems refuses advertised scopes without the mcp part or sso (no metadata), and any that is not a
// scope-token or repeats a kit scope or another; RolesFile's scopes are checked by Check.
func (c Config) advertisedScopeProblems() []error {
	scopes := c.MCP.AdvertisedScopes
	if len(scopes) == 0 {
		return nil
	}
	var errs []error
	if !slices.Contains(c.Parts, "mcp") {
		errs = append(errs, errors.New("mcp.advertised_scopes is set but parts has no mcp"))
	}
	if !c.hasSource("sso") {
		errs = append(errs, errors.New("mcp.advertised_scopes needs sso among identity: without it there is no protected-resource metadata"))
	}
	for i, s := range scopes {
		switch {
		case !scopeToken.MatchString(s):
			errs = append(errs, fmt.Errorf("mcp.advertised_scopes %q must be an RFC 6749 scope-token", s))
		case s == c.Name:
			errs = append(errs, fmt.Errorf("mcp.advertised_scopes %q repeats the tenant's scope", s))
		case s == groupsScope:
			errs = append(errs, fmt.Errorf("mcp.advertised_scopes %q repeats the groups scope", s))
		case slices.Contains(scopes[:i], s):
			errs = append(errs, fmt.Errorf("mcp.advertised_scopes %q is listed twice", s))
		}
	}
	return errs
}

// roleScopeProblems names each scope RolesFile declares that is also advertised.
func (c Config) roleScopeProblems(scopes []string) []string {
	var out []string
	for _, s := range scopes {
		if slices.Contains(c.MCP.AdvertisedScopes, s) {
			out = append(out, fmt.Sprintf("%s: scope %q is also in mcp.advertised_scopes; advertise only scopes it does not declare", RolesFile, s))
		}
	}
	return out
}

// choices refuses duplicates, planned values and unknown values, naming each.
func choices(kind string, values, available, planned []string) []error {
	var errs []error
	seen := map[string]bool{}
	for _, v := range values {
		switch {
		case seen[v]:
			errs = append(errs, fmt.Errorf("%s %q is listed twice", kind, v))
		case slices.Contains(available, v):
		case slices.Contains(planned, v):
			errs = append(errs, fmt.Errorf("%s %q %s", kind, v, notAvailable))
		default:
			errs = append(errs, fmt.Errorf("unknown %s %q; use one of %v", kind, v, available))
		}
		seen[v] = true
	}
	return errs
}

// AvailableParts returns the parts this kit version can generate, sorted.
func AvailableParts() []string {
	return slices.Sorted(maps.Keys(parts))
}

// hasSource reports whether tenantkit.yaml lists the identity source.
func (c Config) hasSource(source string) bool { return slices.Contains(c.Identity, source) }

// hasDirectorySource reports whether a source takes roles from directory groups.
func (c Config) hasDirectorySource() bool {
	return slices.ContainsFunc(c.Identity, func(s string) bool { return slices.Contains(directorySources, s) })
}

// usesDirectory reports whether the API reads the platform's directory: through the ldap sign-in source or for
// directory.ldap.
func (c Config) usesDirectory() bool { return c.hasSource("ldap") || c.Directory.LDAP }

// roleProblems names each role the edge platform would refuse as a directory group when a directory source is
// configured: the platform's role pattern is the tenant-name pattern, at most 32 characters.
func (c Config) roleProblems(roles []string) []string {
	var sources []string
	for _, s := range c.Identity {
		if slices.Contains(directorySources, s) {
			sources = append(sources, s)
		}
	}
	var out []string
	for _, r := range roles {
		if len(sources) > 0 && (!tenantName.MatchString(r) || len(r) > maxTenantLength) {
			out = append(out, fmt.Sprintf("%s: role %q cannot be the directory group %s-%s: with %s among identity, a "+
				"role must match %s and be at most %d characters (no _ or .)", RolesFile, r, c.Name, r,
				strings.Join(sources, " and "), tenantName, maxTenantLength))
		}
	}
	return out
}

// portProblems refuses a port the API cannot bind as uid 10001 without capabilities, a port for a part the tenant
// lacks, and two listeners on one port.
func (c Config) portProblems() []error {
	var errs []error
	for _, p := range []struct {
		key, part string
		port      int
	}{{"api", "api", c.Ports.API}, {"mcp", "mcp", c.Ports.MCP}, {"ui", "ui", c.Ports.UI}} {
		switch {
		case p.port == 0:
		case p.port < 1024 || p.port > 65535:
			errs = append(errs, fmt.Errorf("ports.%s %d must be between 1024 and 65535", p.key, p.port))
		case !slices.Contains(c.Parts, p.part):
			errs = append(errs, fmt.Errorf("ports.%s is set but parts has no %s", p.key, p.part))
		}
	}
	used := map[int]string{c.APIPort(): "api"}
	for _, p := range []struct {
		key  string
		port int
	}{{"mcp", c.MCPPort()}, {"ui", c.UIPort()}} {
		if !slices.Contains(c.Parts, p.key) {
			continue
		}
		if other, ok := used[p.port]; ok {
			errs = append(errs, fmt.Errorf("ports.%s and ports.%s are both %d", other, p.key, p.port))
		}
		used[p.port] = p.key
	}
	return errs
}

// bindProblems refuses a bind key that is not api, mcp (with the mcp part) or a listeners name; a variable name that is
// not upper-case letters, digits and _, or that the kit reads itself; a variable two keys share; an unknown when_unset;
// and off for the kit's own listeners, which always start.
func (c Config) bindProblems() []error {
	var errs []error
	used := map[string]string{}
	for _, key := range slices.Sorted(maps.Keys(c.Bind)) {
		b := c.Bind[key]
		_, listener := c.Listeners[key]
		switch {
		case key == "mcp" && !slices.Contains(c.Parts, "mcp"):
			errs = append(errs, errors.New("bind.mcp is set but parts has no mcp"))
		case key != "api" && key != "mcp" && !listener:
			errs = append(errs, fmt.Errorf("bind.%s: no such listener; use api, mcp or a name in listeners", key))
		}
		switch {
		case !bindVariable.MatchString(b.Env):
			errs = append(errs, fmt.Errorf("bind.%s: variable %q must match %s", key, b.Env, bindVariable))
		case slices.Contains(kitVariables, b.Env) ||
			slices.ContainsFunc(kitVariablePrefixes, func(p string) bool { return strings.HasPrefix(b.Env, p) }):
			errs = append(errs, fmt.Errorf("bind.%s: %s is a variable the kit reads itself", key, b.Env))
		case used[b.Env] != "":
			errs = append(errs, fmt.Errorf("bind.%s and bind.%s both use %s", used[b.Env], key, b.Env))
		default:
			used[b.Env] = key
		}
		switch {
		case b.WhenUnset != "" && b.WhenUnset != "all" && b.WhenUnset != "off":
			errs = append(errs, fmt.Errorf("bind.%s: unknown when_unset %q; use all or off", key, b.WhenUnset))
		case b.WhenUnset == "off" && (key == "api" || key == "mcp"):
			errs = append(errs, fmt.Errorf("bind.%s: when_unset off is for a tenant listener; the kit's own always start", key))
		}
	}
	return errs
}

// listenerProblems refuses a listener name the role pattern refuses, and a listener port that portProblems would
// refuse: out of range, or equal to another listener's or to a port in ports.
func (c Config) listenerProblems() []error {
	var errs []error
	used := map[int]string{c.APIPort(): "ports.api"}
	for _, p := range []struct {
		part string
		port int
	}{{"mcp", c.MCPPort()}, {"ui", c.UIPort()}} {
		if slices.Contains(c.Parts, p.part) {
			used[p.port] = "ports." + p.part
		}
	}
	for _, name := range slices.Sorted(maps.Keys(c.Listeners)) {
		port := c.Listeners[name]
		if !tenantName.MatchString(name) || len(name) > maxTenantLength {
			errs = append(errs, fmt.Errorf("listeners: name %q must match %s and be at most %d characters", name, tenantName, maxTenantLength))
		}
		if port < 1024 || port > 65535 {
			errs = append(errs, fmt.Errorf("listeners.%s %d must be between 1024 and 65535", name, port))
			continue
		}
		if other, ok := used[port]; ok {
			errs = append(errs, fmt.Errorf("%s and listeners.%s are both %d", other, name, port))
			continue
		}
		used[port] = "listeners." + name
	}
	return errs
}
