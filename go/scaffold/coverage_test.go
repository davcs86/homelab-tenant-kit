package scaffold

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// v100Keys are the tenantkit.yaml keys kit v1.0.0 accepted (its Config); v1.0.0 is released, so this never grows.
var v100Keys = []string{"kit", "name", "repository", "module", "image.registry", "parts", "store", "identity",
	"acl.resource_grants", "service_auth", "external_accounts", "exposure"}

// writtenKeys are the keys tenantkit new and upgrade write and no tenant chooses. No covering configuration sets one:
// codegen_digest names a released image, which a kit under test has none of (TestCIRunsTheCodegenImageByDigest renders it).
var writtenKeys = []string{codegenDigestKey}

// v11Coverage pairs each key added since v1.0.0 with its non-default values (nil: any non-zero value) and the part
// combinations a covering configuration must set it with: plan Task 16's table, its mcp.* row one per key (OQ-22).
var v11Coverage = []v11Key{
	{"ports.api", nil, [][]string{{"api"}, {"api", "ui", "mcp"}}},
	{"ports.mcp", nil, [][]string{{"api", "mcp"}, {"api", "ui", "mcp"}}},
	{"ports.ui", nil, [][]string{{"api", "ui", "mcp"}}},
	{"listeners", nil, [][]string{{"api"}, {"api", "mcp"}}},
	{"mcp.max_connections", nil, [][]string{{"api", "mcp"}}},
	{"mcp.advertised_scopes", nil, [][]string{{"api", "mcp"}}},
	{"mcp.wire", slices.DeleteFunc(slices.Clone(mcpWires), func(w string) bool { return w == "connect" }), [][]string{{"api", "mcp"}}},
	{"mcp.server_name", nil, [][]string{{"api", "mcp"}}},
	{"image.repositories", []string{"api", "ui"}, [][]string{{"api", "ui"}, {"api", "mcp"}}},
	{"backup", []string{"false"}, [][]string{{"api", "mcp"}}},
	// v1.3 (Phase 5a Task 4): api-ui-local-sso-v13 and api-mcp-sso-bind; its keys are api, mcp and listener names.
	{"bind", nil, [][]string{{"api", "ui"}, {"api", "mcp"}}},
	// v1.3 (Phase 5a Task 5): api-ui-local-sso-v13.
	{"store_options.secure_delete", nil, [][]string{{"api", "ui"}}},
	// v1.3 (Phase 5a Task 8): api-ui-local-sso-v13 and api-ldap-postgres-directory.
	{"audit.usernames", []string{"hashed"}, [][]string{{"api", "ui"}, {"api"}}},
	// v1.3 (Phase 5a Task 10): api-ui-local-sso-v13 and api-ldap-postgres-directory; refused with mcp (OQ-11).
	{"directory.ldap", nil, [][]string{{"api", "ui"}, {"api"}}},
	// v1.3 (Phase 5a Task 14): api-ui-local-screens-off has both off, and api-ui-local-sso-v13 token_screen only, so
	// the one directory configuration keeps the users screen's unlink and relink tests (owner decision 2026-12-11);
	// each needs the ui part (decision 24).
	{"ui.user_screens", []string{"false"}, [][]string{{"api", "ui"}}},
	{"ui.token_screen", []string{"false"}, [][]string{{"api", "ui"}}},
	// v1.4 (Phase 6 Task A8): api-ui-local-sso-v14. Public paths need the ui part (G23); the CLI switch any parts.
	{"ui.public_paths", nil, [][]string{{"api", "ui"}}},
	{"admin_cli.unlink", []string{"false"}, [][]string{{"api", "ui"}}},
	// v1.4 (Phase 6 Task A2): api-ui-local-sso-v14, happybabytracker's lifetimes (§6.8 :466-468).
	{"sessions.ttl", nil, [][]string{{"api", "ui"}}},
	{"sessions.sliding", nil, [][]string{{"api", "ui"}}},
	{"sessions.touch_interval", nil, [][]string{{"api", "ui"}}},
	{"sessions.roles", nil, [][]string{{"api", "ui"}}},
	// v1.4 (Phase 6 Task A6): api-ui-local-sso-v14, happybabytracker's one role per kid (§6.9).
	{"acl.one_role_per_resource", nil, [][]string{{"api", "ui"}}},
	// v1.4.2 (Phase 6 Task B9): api-ui-local-sso-v14, whose overlay confines member, the first role without user
	// administration, as happybabytracker confines its admin.
	{"ui.e2e_role", nil, [][]string{{"api", "ui"}}},
	// v1.5 (offline outbox Task 8): api-ui-local-offline, the kit's offline shell and routes (spec 2026-12-15 §11).
	{"ui.offline", []string{"true"}, [][]string{{"api", "ui"}}},
	// v1.9 (owner, 2026-12-24): api-ui-local-offline, whose overlay's tests read the name on the pages.
	{"ui.product_name", nil, [][]string{{"api", "ui"}}},
}

type v11Key struct {
	key    string
	values []string
	parts  [][]string
}

// configKeys lists tenantkit.yaml's keys from Config's yaml tags, a nested struct's as <key>.<subkey>.
func configKeys(t reflect.Type, prefix string) []string {
	var out []string
	for f := range t.Fields() {
		key := prefix + strings.Split(f.Tag.Get("yaml"), ",")[0]
		if f.Type.Kind() == reflect.Struct {
			out = append(out, configKeys(f.Type, key+".")...)
			continue
		}
		out = append(out, key)
	}
	return out
}

// keyValues returns the values cfg sets for key: a map's keys, a pointer's or a string's value, "set" for any other
// non-zero value, nothing for a zero one.
func keyValues(cfg Config, key string) []string {
	v := reflect.ValueOf(cfg)
	for name := range strings.SplitSeq(key, ".") {
		i := slices.IndexFunc(slices.Collect(v.Type().Fields()), func(f reflect.StructField) bool {
			return strings.Split(f.Tag.Get("yaml"), ",")[0] == name
		})
		v = v.Field(i)
	}
	switch {
	case v.IsZero():
		return nil
	case v.Kind() == reflect.Map:
		var keys []string
		for _, k := range v.MapKeys() {
			keys = append(keys, k.String())
		}
		return slices.Sorted(slices.Values(keys))
	case v.Kind() == reflect.Pointer:
		return []string{fmt.Sprint(v.Elem().Interface())}
	case v.Kind() == reflect.String:
		return []string{v.String()}
	}
	return []string{"set"}
}

// Every v1.1 option is covered (spec 2026-12-09 G10): each non-default value of each key added since v1.0.0 is set
// by a covering configuration, with each part combination Task 16's table pairs it with. A key Config gains is
// a v1.0.0 key, one the kit writes (writtenKeys) or must join v11Coverage, so no new option escapes the audit.
func TestEveryV11OptionIsCovered(t *testing.T) {
	keys := configKeys(reflect.TypeFor[Config](), "")
	for _, k := range keys {
		in := 0
		for _, listed := range []bool{slices.Contains(v100Keys, k), slices.Contains(writtenKeys, k),
			slices.ContainsFunc(v11Coverage, func(c v11Key) bool { return c.key == k })} {
			if listed {
				in++
			}
		}
		if in != 1 {
			t.Errorf("tenantkit.yaml key %s must be in exactly one of v100Keys, writtenKeys and v11Coverage", k)
		}
	}
	for _, k := range writtenKeys {
		if !slices.Contains(keys, k) {
			t.Errorf("writtenKeys lists %s, which Config does not have", k)
		}
	}
	for _, k := range v100Keys {
		if !slices.Contains(keys, k) {
			t.Errorf("v100Keys lists %s, which Config no longer has", k)
		}
	}
	configs := map[string]Config{}
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		configs[name] = cfg
	}
	for _, c := range v11Coverage {
		if !slices.Contains(keys, c.key) {
			t.Errorf("v11Coverage lists %s, which Config does not have", c.key)
			continue
		}
		nonDefault := func(cfg Config) []string {
			got := keyValues(cfg, c.key)
			if c.values == nil {
				return got
			}
			return slices.DeleteFunc(got, func(v string) bool { return !slices.Contains(c.values, v) })
		}
		seen := map[string]bool{}
		for _, cfg := range configs {
			for _, v := range nonDefault(cfg) {
				seen[v] = true
			}
		}
		if len(seen) == 0 {
			t.Errorf("no covering configuration sets %s", c.key)
		}
		for _, v := range c.values {
			if !seen[v] {
				t.Errorf("no covering configuration sets %s to %s", c.key, v)
			}
		}
		for _, parts := range c.parts {
			if !slices.ContainsFunc(slices.Collect(maps.Values(configs)), func(cfg Config) bool {
				return sameParts(cfg.Parts, parts) && len(nonDefault(cfg)) > 0
			}) {
				t.Errorf("no covering configuration with parts %v sets %s", parts, c.key)
			}
		}
	}
}

// sameParts reports whether a and b hold the same parts in any order.
func sameParts(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// The offline sample runs on both stores and with both sign-ins (spec 2026-12-15 §11): its SQL and its e2e sign-in
// differ between them, so ui.offline is covered with each.
func TestOfflineIsCoveredOnBothStoresAndSignIns(t *testing.T) {
	stores, signIns := map[string]bool{}, map[string]bool{}
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !cfg.Offline() {
			continue
		}
		stores[cfg.Store] = true
		for _, id := range cfg.Identity {
			signIns[id] = true
		}
	}
	for _, s := range []string{"sqlite", "postgres"} {
		if !stores[s] {
			t.Errorf("no covering configuration sets ui.offline with store %s", s)
		}
	}
	for _, id := range []string{"local", "sso"} {
		if !signIns[id] {
			t.Errorf("no covering configuration sets ui.offline with identity %s", id)
		}
	}
}

// Kit v1.5.4: the offline sample runs with a sliding session, whose answers set the cookie again, so its tests end a
// session on the server (offline-items.spec.ts).
func TestOfflineIsCoveredWithSlidingSessions(t *testing.T) {
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if cfg.Offline() && keyValues(cfg, "sessions.sliding") != nil {
			return
		}
	}
	t.Error("no covering configuration sets ui.offline with sessions.sliding")
}
