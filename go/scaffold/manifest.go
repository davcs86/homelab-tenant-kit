package scaffold

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"go.yaml.in/yaml/v3"
)

//go:embed edgeschema/tenant-manifest.schema.json
var vendoredSchemaJSON []byte

const manifestSchemaURL = "tenant-manifest.schema.json"

// edgeSchema is the platform schema generated manifests follow: the vendored copy, which only tests replace.
var edgeSchema = struct {
	sync.Mutex
	json     []byte
	compiled *jsonschema.Schema
}{json: vendoredSchemaJSON}

func manifestSchema() (*jsonschema.Schema, error) {
	edgeSchema.Lock()
	defer edgeSchema.Unlock()
	if edgeSchema.compiled != nil {
		return edgeSchema.compiled, nil
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(edgeSchema.json))
	if err != nil {
		return nil, err
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(manifestSchemaURL, doc); err != nil {
		return nil, err
	}
	edgeSchema.compiled, err = c.Compile(manifestSchemaURL)
	return edgeSchema.compiled, err
}

// schemaHasRoleGroups reports whether the platform schema defines top-level roles and groups on both kinds of
// OIDC client: the keys that make the platform create <tenant>-<role> groups and release the groups claim.
func schemaHasRoleGroups() bool {
	edgeSchema.Lock()
	b := edgeSchema.json
	edgeSchema.Unlock()
	var s struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Defs       struct {
			OIDCClient struct {
				OneOf []struct {
					Properties map[string]json.RawMessage `json:"properties"`
				} `json:"oneOf"`
			} `json:"oidc_client"`
		} `json:"$defs"`
	}
	if json.Unmarshal(b, &s) != nil || s.Properties["roles"] == nil || len(s.Defs.OIDCClient.OneOf) == 0 {
		return false
	}
	for _, kind := range s.Defs.OIDCClient.OneOf {
		if kind.Properties["groups"] == nil {
			return false
		}
	}
	return true
}

// schemaHasRoles reports whether the platform schema defines top-level roles: the key that makes the platform create
// the directory groups <tenant>-<role>, which every directory source reads.
func schemaHasRoles() bool {
	var s struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	return json.Unmarshal(vendoredSchema(), &s) == nil && s.Properties["roles"] != nil
}

// schemaHasLDAP reports whether the platform schema defines a top-level ldap: the key that gives the tenant's API a
// read-only account in the platform's directory.
func schemaHasLDAP() bool {
	var s struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	return json.Unmarshal(vendoredSchema(), &s) == nil && s.Properties["ldap"] != nil
}

func vendoredSchema() []byte {
	edgeSchema.Lock()
	defer edgeSchema.Unlock()
	return edgeSchema.json
}

// ValidateManifest checks a manifest against the edge platform's schema, vendored in edgeschema/.
func ValidateManifest(manifest []byte) error {
	sch, err := manifestSchema()
	if err != nil {
		return fmt.Errorf("scaffold: manifest schema: %w", err)
	}
	var v any
	if err := yaml.Unmarshal(manifest, &v); err != nil {
		return fmt.Errorf("%s: %w", ManifestFile, err)
	}
	// Through JSON, so the validator sees JSON types only.
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("%s: %w", ManifestFile, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("%s: %w", ManifestFile, err)
	}
	if err := sch.Validate(doc); err != nil {
		return fmt.Errorf("%s: %w", ManifestFile, err)
	}
	if problems := edgeManifestProblems(v); len(problems) > 0 {
		return fmt.Errorf("%s: the edge platform would refuse it:\n  %s", ManifestFile, strings.Join(problems, "\n  "))
	}
	return nil
}

// CheckManifest validates the repository's platform-tenant.yml and that it names the tenant of tenantkit.yaml.
func CheckManifest(dir string) error {
	cfg, err := readConfig(dir)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return fmt.Errorf("scaffold: %w", err)
	}
	if err := ValidateManifest(b); err != nil {
		return err
	}
	var m struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return err
	}
	if m.Name != cfg.Name {
		return fmt.Errorf("%s: name %q is not %s's %q", ManifestFile, m.Name, ConfigFile, cfg.Name)
	}
	problems, err := manifestProblems(dir, cfg)
	if err != nil {
		return err
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

// partManifest returns the entries part needs in platform-tenant.yml, or nil when it needs none.
func partManifest(cfg Config, part string) ([]byte, error) {
	partsMu.RLock()
	p, ok := parts[part]
	partsMu.RUnlock()
	if !ok || p.Manifest == nil {
		return nil, nil
	}
	return p.Manifest(cfg)
}

// manifestProblems names each entry a configured part needs that platform-tenant.yml lacks.
func manifestProblems(dir string, cfg Config) ([]string, error) {
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return []string{ManifestFile + ": " + err.Error()}, nil
	}
	var have any
	if err := yaml.Unmarshal(b, &have); err != nil {
		return []string{ManifestFile + ": " + err.Error()}, nil
	}
	var problems []string
	m, _ := have.(map[string]any)
	services, _ := m["services"].(map[string]any)
	api, _ := services["api"].(map[string]any)
	env, _ := api["env"].(map[string]any)
	// A bind variable reaches the API only through the manifest; with when_unset: all, leaving it out is deliberate.
	for _, key := range slices.Sorted(maps.Keys(cfg.Bind)) {
		b := cfg.Bind[key]
		if _, set := env[b.Env]; set || b.WhenUnset == "all" {
			continue
		}
		unset := "set it empty for all interfaces"
		if b.WhenUnset == "off" {
			unset = "set it empty to leave " + key + " off"
		}
		problems = append(problems, fmt.Sprintf("%s: bind.%s needs services.api.env.%s (%s)", ManifestFile, key, b.Env, unset))
	}
	if cfg.Store == "postgres" {
		// An import reads into a SQLite store; main.go refuses these at start too.
		for _, name := range []string{"IMPORT_FROM", "IMPORT_FILE"} {
			if _, set := env[name]; set {
				problems = append(problems, fmt.Sprintf("%s: services.api.env.%s needs store: sqlite; this service's store is postgres", ManifestFile, name))
			}
		}
	}
	for _, part := range cfg.Parts {
		lacking, _, err := lacks(cfg, part, have)
		if err != nil {
			return nil, err
		}
		for _, m := range lacking {
			problems = append(problems, fmt.Sprintf("%s: part %s needs %s", ManifestFile, part, m))
		}
	}
	return problems, nil
}

// partProblems returns the entries part needs that platform-tenant.yml lacks, and the part's whole snippet.
func partProblems(dir string, cfg Config, part string) ([]string, []byte, error) {
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil, nil, fmt.Errorf("scaffold: %w", err)
	}
	var have any
	if err := yaml.Unmarshal(b, &have); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", ManifestFile, err)
	}
	return lacks(cfg, part, have)
}

func lacks(cfg Config, part string, have any) ([]string, []byte, error) {
	snippet, err := partManifest(cfg, part)
	if err != nil || len(bytes.TrimSpace(snippet)) == 0 {
		return nil, nil, err
	}
	var want any
	if err := yaml.Unmarshal(snippet, &want); err != nil {
		return nil, nil, fmt.Errorf("scaffold: part %s's manifest entries: %w", part, err)
	}
	return missing(want, have, ""), snippet, nil
}

// missing describes what of want is not in have: a map needs each of want's keys, a list needs an
// element holding each of want's elements, and a scalar must be equal.
func missing(want, have any, at string) []string {
	switch w := want.(type) {
	case map[string]any:
		h, _ := have.(map[string]any)
		var out []string
		for _, k := range slices.Sorted(maps.Keys(w)) {
			p := k
			if at != "" {
				p = at + "." + k
			}
			out = append(out, missing(w[k], h[k], p)...)
		}
		return out
	case []any:
		h, _ := have.([]any)
		var out []string
		for _, we := range w {
			if !slices.ContainsFunc(h, func(he any) bool { return len(missing(we, he, at)) == 0 }) {
				b, _ := json.Marshal(we)
				out = append(out, fmt.Sprintf("%s: an entry %s", at, b))
			}
		}
		return out
	default:
		if tenantSized[at] {
			if ok, pattern := isSize(have); !ok {
				return []string{fmt.Sprintf("%s, a size the platform schema accepts (%s; %v by default)", at, pattern, want)}
			}
			return nil
		}
		if !reflect.DeepEqual(want, have) {
			return []string{fmt.Sprintf("%s = %v", at, want)}
		}
		return nil
	}
}

// tenantSized are the paths of a part's snippet whose value is the tenant's to size (spec 2026-12-09 G15, OQ-16): check
// takes any size the platform schema accepts there, where every other scalar must equal the snippet's.
var tenantSized = map[string]bool{"services.ui.mem_limit": true}

// memLimitPattern is the platform schema's pattern for a service's mem_limit, nil when the schema has none.
func memLimitPattern() *regexp.Regexp {
	var s struct {
		Defs struct {
			Service struct {
				Properties struct {
					MemLimit struct {
						Pattern string `json:"pattern"`
					} `json:"mem_limit"`
				} `json:"properties"`
			} `json:"service"`
		} `json:"$defs"`
	}
	if json.Unmarshal(vendoredSchema(), &s) != nil || s.Defs.Service.Properties.MemLimit.Pattern == "" {
		return nil
	}
	re, err := regexp.Compile(s.Defs.Service.Properties.MemLimit.Pattern)
	if err != nil {
		return nil
	}
	return re
}

// isSize reports whether have is a string the platform schema's mem_limit pattern accepts, and names that pattern.
// Without a pattern in the schema any non-empty string is a size.
func isSize(have any) (ok bool, pattern string) {
	s, isString := have.(string)
	re := memLimitPattern()
	if re == nil {
		return isString && s != "", "a non-empty string"
	}
	return isString && re.MatchString(s), re.String()
}

// ManifestMemLimit returns services.<service>.mem_limit of dir's platform-tenant.yml, the limit the edge runs the
// service at, refusing one that is missing or that the platform schema would refuse. The smokes run at it.
func ManifestMemLimit(dir, service string) (string, error) {
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return "", fmt.Errorf("scaffold: %w", err)
	}
	var m struct {
		Services map[string]struct {
			MemLimit any `yaml:"mem_limit"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return "", fmt.Errorf("%s: %w", ManifestFile, err)
	}
	have := m.Services[service].MemLimit
	if have == nil {
		return "", fmt.Errorf("%s: services.%s.mem_limit is missing", ManifestFile, service)
	}
	if ok, pattern := isSize(have); !ok {
		return "", fmt.Errorf("%s: services.%s.mem_limit is not a size the platform schema accepts (%s)", ManifestFile, service, pattern)
	}
	return have.(string), nil
}

// offlineBodyLimit is the least body_limit ui.offline needs on a UI route: the outbox's batch is up to 56 KB.
const offlineBodyLimit = 64_000

// sizeUnits are the byte multiples of the units the platform schema's size pattern has today.
var sizeUnits = map[string]int64{"": 1, "B": 1, "KB": 1000, "MB": 1000_000, "KiB": 1 << 10, "MiB": 1 << 20}

// sizeStringPattern is the platform schema's pattern for a size written as a string, nil when the schema has none.
func sizeStringPattern() *regexp.Regexp {
	var s struct {
		Defs struct {
			Size struct {
				OneOf []struct {
					Pattern string `json:"pattern"`
				} `json:"oneOf"`
			} `json:"size"`
		} `json:"$defs"`
	}
	if json.Unmarshal(vendoredSchema(), &s) != nil {
		return nil
	}
	for _, alt := range s.Defs.Size.OneOf {
		if re, err := regexp.Compile(alt.Pattern); alt.Pattern != "" && err == nil {
			return re
		}
	}
	return nil
}

var sizeParts = regexp.MustCompile(`^([0-9]+)([A-Za-z]*)$`)

// sizeBytes reads a manifest size as bytes: an integer, or a string the schema's size pattern accepts with a unit this
// kit knows. A unit the schema gains later reads as not ok, so check names it rather than misreading it.
func sizeBytes(v any) (int64, bool) {
	switch v := v.(type) {
	case int:
		return int64(v), true
	case string:
		re := sizeStringPattern()
		m := sizeParts.FindStringSubmatch(v)
		if re == nil || !re.MatchString(v) || m == nil {
			return 0, false
		}
		unit, known := sizeUnits[m[2]]
		n, err := strconv.ParseInt(m[1], 10, 64)
		if !known || err != nil {
			return 0, false
		}
		return n * unit, true
	}
	return 0, false
}

// offlineBodyLimitProblems names each route to the ui service in platform-tenant.yml whose body_limit is under 64KB.
func offlineBodyLimitProblems(dir string) []string {
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return nil // manifestProblems names it
	}
	var m struct {
		Routes map[string]map[string]any `yaml:"routes"`
	}
	if yaml.Unmarshal(b, &m) != nil {
		return nil
	}
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(m.Routes)) {
		r := m.Routes[name]
		if r["service"] != "ui" {
			continue
		}
		if n, ok := sizeBytes(r["body_limit"]); !ok || n < offlineBodyLimit {
			problems = append(problems, fmt.Sprintf("%s: ui.offline needs routes.%s.body_limit of at least 64KB, for the outbox's batch of up to 56 KB", ManifestFile, name))
		}
	}
	return problems
}
