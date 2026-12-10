package scaffold

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// bindBase is a tenant with every kind of listener a bind entry may name: api, mcp and two of its own.
const bindBase = "kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\nimage: {registry: ghcr.io/example}\n" +
	"parts: [api, mcp]\nstore: sqlite\nidentity: [local]\nacl: {resource_grants: false}\nservice_auth: token\n" +
	"exposure: private\nlisteners: {probe: 9101, relay: 9102}\n"

// TestBindProblems: tenantkit.yaml's bind (spec 2026-12-09 §6.1, v1.3; OQ-3) names a variable per listener, the kit's
// own included; tenantkit.yaml refuses an entry no listener answers to, a name the kit could not read or reads itself,
// a variable two entries share, and off for a listener of the kit's.
func TestBindProblems(t *testing.T) {
	for _, c := range []struct{ base, bind, want string }{
		{bindBase, "{ui: UI_ADDR}", `bind.ui: no such listener; use api, mcp or a name in listeners`},
		{bindBase, "{other: OTHER_ADDR}", `bind.other: no such listener; use api, mcp or a name in listeners`},
		{strings.Replace(bindBase, "parts: [api, mcp]", "parts: [api]", 1), "{mcp: MCP_ADDR}", "bind.mcp is set but parts has no mcp"},
		{bindBase, "{api: api_addr}", `bind.api: variable "api_addr" must match ^[A-Z][A-Z0-9_]{0,63}$`},
		{bindBase, "{api: 9API}", `bind.api: variable "9API" must match`},
		{bindBase, "{api: API-ADDR}", `bind.api: variable "API-ADDR" must match`},
		{bindBase, "{api: A" + strings.Repeat("B", 64) + "}", "must match ^[A-Z][A-Z0-9_]{0,63}$"},
		{bindBase, "{api: ''}", `bind.api: variable "" must match`},
		{bindBase, "{probe: {when_unset: off}}", `bind.probe: variable "" must match`},
		{bindBase, "{api: DATA_DIR}", "bind.api: DATA_DIR is a variable the kit reads itself"},
		{bindBase, "{api: AUTH_MODE}", "bind.api: AUTH_MODE is a variable the kit reads itself"},
		{bindBase, "{api: INTERNAL_API_TOKEN}", "bind.api: INTERNAL_API_TOKEN is a variable the kit reads itself"},
		{bindBase, "{api: IMPORT_FROM}", "bind.api: IMPORT_FROM is a variable the kit reads itself"},
		{bindBase, "{api: IMPORT_FILE}", "bind.api: IMPORT_FILE is a variable the kit reads itself"},
		{bindBase, "{api: OIDC_ISSUER}", "bind.api: OIDC_ISSUER is a variable the kit reads itself"},
		{bindBase, "{probe: LDAP_ADDR}", "bind.probe: LDAP_ADDR is a variable the kit reads itself"},
		{bindBase, "{probe: LDAP_URL}", "bind.probe: LDAP_URL is a variable the kit reads itself"},
		{bindBase, "{probe: MCP_OAUTH_ISSUER}", "bind.probe: MCP_OAUTH_ISSUER is a variable the kit reads itself"},
		{bindBase, "{probe: MCP_OAUTH_RESOURCE}", "bind.probe: MCP_OAUTH_RESOURCE is a variable the kit reads itself"},
		{bindBase, "{probe: MCP_ACCEPT_ACCESS_TOKENS}", "bind.probe: MCP_ACCEPT_ACCESS_TOKENS is a variable the kit reads itself"},
		{bindBase, "{probe: DATABASE_URL}", "bind.probe: DATABASE_URL is a variable the kit reads itself"},
		{bindBase, "{probe: SERVICE_KEYS}", "bind.probe: SERVICE_KEYS is a variable the kit reads itself"},
		{bindBase, "{probe: AUDIT_KEY}", "bind.probe: AUDIT_KEY is a variable the kit reads itself"},
		{bindBase, "{probe: EXTERNAL_ACCOUNTS}", "bind.probe: EXTERNAL_ACCOUNTS is a variable the kit reads itself"},
		{bindBase, "{probe: DATABASE_ADDR}", "bind.probe: DATABASE_ADDR is a variable the kit reads itself"},
		{bindBase, "{api: SHARED_ADDR, relay: {env: SHARED_ADDR}}", "bind.api and bind.relay both use SHARED_ADDR"},
		{bindBase, "{api: {env: API_ADDR, when_unset: off}}", "bind.api: when_unset off is for a tenant listener; the kit's own always start"},
		{bindBase, "{mcp: {env: ADDR_MCP, when_unset: off}}", "bind.mcp: when_unset off is for a tenant listener; the kit's own always start"},
		{bindBase, "{relay: {env: RELAY_ADDR, when_unset: never}}", `bind.relay: unknown when_unset "never"; use all or off`},
		{bindBase, "{relay: {env: RELAY_ADDR, port: 9102}}", `unknown bind field "port"; use env and when_unset`},
		{bindBase, "{relay: [RELAY_ADDR]}", "a bind entry is a variable name or {env, when_unset}"},
		{bindBase, "[API_ADDR]", "cannot unmarshal !!seq into map[string]scaffold.BindEntry"},
	} {
		_, err := ParseConfig([]byte(c.base + "bind: " + c.bind + "\n"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("bind: %s: got %v, want an error containing %q", c.bind, err, c.want)
		}
	}
	for bind, want := range map[string]map[string]BindEntry{
		"{api: API_ADDR}": {"api": {Env: "API_ADDR"}},
		// MCP_ADDR is the MCP listener's own variable (api-mcp-sso-bind); only the MCP settings the kit reads are refused.
		"{mcp: MCP_ADDR}": {"mcp": {Env: "MCP_ADDR"}},
		"{api: API_ADDR, mcp: {env: ADDR_FOR_MCP, when_unset: all}, probe: PROBE_ADDR, relay: {env: RELAY_ADDR, when_unset: off}}": {
			"api": {Env: "API_ADDR"}, "mcp": {Env: "ADDR_FOR_MCP", WhenUnset: "all"}, "probe": {Env: "PROBE_ADDR"},
			"relay": {Env: "RELAY_ADDR", WhenUnset: "off"}},
		"{relay: {env: R" + strings.Repeat("_", 63) + "}}": {"relay": {Env: "R" + strings.Repeat("_", 63)}},
		"{}": {},
	} {
		cfg, err := ParseConfig([]byte(bindBase + "bind: " + bind + "\n"))
		if err != nil {
			t.Errorf("bind: %s refused: %v", bind, err)
			continue
		}
		if len(cfg.Bind) != len(want) {
			t.Errorf("bind: %s parsed as %v, want %v", bind, cfg.Bind, want)
		}
		for k, w := range want {
			if cfg.Bind[k] != w {
				t.Errorf("bind: %s: %s parsed as %+v, want %+v", bind, k, cfg.Bind[k], w)
			}
		}
	}
}

// TestBindIsRenderedOnlyWhenSet: without bind, main.go keeps v1.2's constant addresses; with it, each bound address
// comes from its variable, a bound tenant listener's from listenerBinds, and the manifest and the smoke contract name
// the variables.
func TestBindIsRenderedOnlyWhenSet(t *testing.T) {
	render := func(config string) map[string]string {
		t.Helper()
		cfg, err := ParseConfig([]byte(config))
		if err != nil {
			t.Fatal(err)
		}
		files, err := Render(cfg)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, f := range files {
			out[f.Path] = string(f.Data)
		}
		return out
	}
	const main = "api/cmd/reports-api/main.go"
	without := render(bindBase)
	for _, want := range []string{`listenAddr        = ":8080"`, `const mcpListenAddr = ":8081"`} {
		if !strings.Contains(without[main], want) {
			t.Errorf("without bind, main.go lacks %q", want)
		}
	}
	for _, unwanted := range []string{"BindAddr", "listenerBinds", "BindHost"} {
		if strings.Contains(without[main], unwanted) {
			t.Errorf("without bind, main.go holds %q", unwanted)
		}
	}
	with := render(bindBase + "bind: {api: API_ADDR, mcp: MCP_ADDR, probe: PROBE_ADDR, relay: {env: RELAY_ADDR, when_unset: off}}\n")
	for path, wants := range map[string][]string{
		main: {`listenAddr, err := app.BindAddr(getenv, "API_ADDR", apiPort)`,
			`mcpListenAddr, err := app.BindAddr(getenv, "MCP_ADDR", mcpPort)`,
			`var listenerBinds = map[string]app.Bind{"probe": {Env: "PROBE_ADDR", Port: 9101}, "relay": {Env: "RELAY_ADDR", Port: 9102, OffWhenUnset: true}}`},
		ManifestFile:                {`      API_ADDR: ""`, `      MCP_ADDR: ""`, `      PROBE_ADDR: ""`, `      RELAY_ADDR: ""`},
		"scripts/smoke-contract.sh": {`SMOKE_ENV=(PROBE_ADDR=0.0.0.0:9101)`},
		"scripts/smoke.sh":          {`"msg":"listener off: relay"`, `"listener":"probe"`},
	} {
		for _, want := range wants {
			if !strings.Contains(with[path], want) {
				t.Errorf("with bind, %s lacks %q", path, want)
			}
		}
	}
	// when_unset: all may be absent from the manifest, so the skeleton leaves it out.
	all := render(bindBase + "bind: {probe: {env: PROBE_ADDR, when_unset: all}}\n")
	if strings.Contains(all[ManifestFile], "PROBE_ADDR") {
		t.Error("the manifest names a variable whose entry is when_unset: all")
	}
}

// TestCheckRequiresBindVariables: a bind variable must reach the API through services.api.env, unless its entry says
// unset is all interfaces (when_unset: all).
func TestCheckRequiresBindVariables(t *testing.T) {
	dir := newRepo(t, bindBase+"bind: {api: API_ADDR, probe: {env: PROBE_ADDR, when_unset: all}, relay: {env: RELAY_ADDR, when_unset: off}}\n")
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("a new tenant: problems %v, err %v", problems, err)
	}
	path := filepath.Join(dir, ManifestFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for line := range strings.Lines(string(b)) {
		if !strings.Contains(line, "API_ADDR:") && !strings.Contains(line, "RELAY_ADDR:") {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(kept, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		ManifestFile + ": bind.api needs services.api.env.API_ADDR (set it empty for all interfaces)",
		ManifestFile + ": bind.relay needs services.api.env.RELAY_ADDR (set it empty to leave relay off)",
	} {
		if !slices.Contains(problems, want) {
			t.Errorf("problems %v lack %q", problems, want)
		}
	}
	if slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, "PROBE_ADDR") }) {
		t.Errorf("problems %v name PROBE_ADDR, whose entry is when_unset: all", problems)
	}
}
