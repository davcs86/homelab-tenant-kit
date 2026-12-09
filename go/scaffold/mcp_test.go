package scaffold

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/identity"
	"github.com/davcs86/homelab-tenant-kit/go/mcp"
)

var (
	mcpConfig   = strings.Replace(baseConfig, "parts: [api]", "parts: [api, mcp]", 1)
	uiMCPConfig = strings.Replace(baseConfig, "parts: [api]", "parts: [api, ui, mcp]", 1)
)

// wantMCPRoute is the manifest route of the MCP listener: the edge's mcp kind, which publishes /mcp and
// its protected-resource metadata only, with a body cap equal to the listener's.
var wantMCPRoute = map[string]any{
	"service": "api", "port": 8081, "kind": "mcp", "path": "/mcp", "body_limit": 1 << 20,
	"rate_limits": []any{map[string]any{"name": "mcp"}},
}

func TestMCPPartServesASecondListener(t *testing.T) {
	dir := newRepo(t, mcpConfig)
	tree := snapshot(t, dir)
	main := tree[filepath.Join("api", "cmd", "reports-api", "main.go")].data
	for _, want := range []string{`mcpListenAddr = ":8081"`, "mcp.NewGuard(identitySources", "mcp.Methods(apiv1.Methods", "mcp.ConnectDispatcher("} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q", want)
		}
	}
	if d := tree[filepath.Join("api", "Dockerfile")].data; !strings.Contains(d, "EXPOSE 8080 8081\n") {
		t.Error("the API image does not expose the MCP listener")
	}
	m := manifestOf(t, dir)
	routes, _ := m["routes"].(map[string]any)
	if len(routes) != 1 || !reflect.DeepEqual(routes["mcp"], wantMCPRoute) {
		t.Fatalf("routes %v, want only mcp: %v", routes, wantMCPRoute)
	}
	if err := CheckManifest(dir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tree[filepath.Join(".agents", "tenantkit.md")].data, "add-mcp-tool") {
		t.Error(".agents/tenantkit.md does not point at the add-mcp-tool skill")
	}
}

func TestWithoutMCPThereIsNoMCPListener(t *testing.T) {
	dir := newRepo(t, uiConfig)
	tree := snapshot(t, dir)
	main := tree[filepath.Join("api", "cmd", "reports-api", "main.go")].data
	if strings.Contains(main, "mcpListenAddr") || strings.Contains(main, "/mcp") {
		t.Error("main.go serves MCP without the mcp part")
	}
	if routes, _ := manifestOf(t, dir)["routes"].(map[string]any); routes["mcp"] != nil {
		t.Error("the manifest routes MCP without the mcp part")
	}
	// The sample tool is declared either way, so adding mcp later changes no tenant file.
	if !strings.Contains(tree[filepath.Join("proto", "reports", "v1", "reports.proto")].data, "tenantkit.auth.v1.mcp_tool") {
		t.Error("the sample contract marks no MCP tool")
	}
}

// TestAddMCPMatchesNew: adding mcp to an API-and-UI tenant gives the tree of generating all three parts.
func TestAddMCPMatchesNew(t *testing.T) {
	added := newRepo(t, uiConfig)
	var out bytes.Buffer
	if err := Add(context.Background(), added, "mcp", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "kind: mcp") {
		t.Fatalf("add mcp did not print the route:\n%s", out.String())
	}
	fresh := newRepo(t, uiMCPConfig)
	want, got := snapshot(t, fresh), snapshot(t, added)
	delete(want, ManifestFile)
	delete(got, ManifestFile)
	if d := diffTrees(want, got); len(d) > 0 {
		t.Fatalf("add mcp and new with [api, ui, mcp] differ:\n%s", strings.Join(d, "\n"))
	}
	problems, err := Check(added)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, "routes.mcp") }) {
		t.Fatalf("before the merge, problems %v do not name routes.mcp", problems)
	}
	manifest, err := os.ReadFile(filepath.Join(fresh, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(added, ManifestFile), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	if problems, err := Check(added); err != nil || len(problems) > 0 {
		t.Fatalf("after the merge: problems %v, err %v", problems, err)
	}
	routes, _ := manifestOf(t, fresh)["routes"].(map[string]any)
	if len(routes) != 2 || routes["ui"] == nil || !reflect.DeepEqual(routes["mcp"], wantMCPRoute) {
		t.Fatalf("routes %v", routes)
	}
}

func TestMCPBodyLimitIsTheListenersCap(t *testing.T) {
	if mcpBodyLimit != mcp.MaxBodyBytes {
		t.Fatalf("the route's body_limit %d differs from the listener's cap %d", mcpBodyLimit, mcp.MaxBodyBytes)
	}
}

// TestExternalAccountsReachTheService: tenantkit.yaml's choice is the service's default, provision when unset.
func TestExternalAccountsReachTheService(t *testing.T) {
	if !slices.Equal(ExternalAccountChoices, []string{string(identity.ProvisionAccounts), string(identity.ExistingAccounts)}) {
		t.Fatalf("choices %v differ from the identity package's", ExternalAccountChoices)
	}
	for cfg, want := range map[string]string{
		baseConfig: `default:"provision"`,
		baseConfig + "external_accounts: existing\n": `default:"existing"`,
	} {
		main := snapshot(t, newRepo(t, cfg))[filepath.Join("api", "cmd", "reports-api", "main.go")].data
		if !strings.Contains(main, "`env:\"EXTERNAL_ACCOUNTS\" "+want+"`") {
			t.Errorf("main.go does not default EXTERNAL_ACCOUNTS to %s", want)
		}
	}
}

// TestMCPHealthzWired: the MCP listener serves /healthz with the store check only, behind mcp.max_connections (0, no
// cap, by default), and the smoke test asks for it without a token (spec 2026-12-09 G5).
func TestMCPHealthzWired(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-mcp-local-cap.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	capped, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ParseConfig([]byte(mcpConfig))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cfg   Config
		limit string
	}{{plain, "const mcpMaxConnections = 0\n"}, {capped, "const mcpMaxConnections = 2\n"}} {
		files, err := Render(c.cfg)
		if err != nil {
			t.Fatal(err)
		}
		byPath := map[string]string{}
		for _, f := range files {
			byPath[f.Path] = string(f.Data)
		}
		for path, wants := range map[string][]string{
			"api/cmd/reports-api/main.go": {c.limit, "guard.Health = health.Handler(db.Check())\n",
				"server, err := mcp.NewServer(tools, mcp.ConnectDispatcher(mux))\n\tif err != nil {\n\t\treturn nil, err\n\t}\n" +
					"\treturn mcp.Cap(guard.Handler(server), mcpMaxConnections), nil\n"},
			"scripts/smoke.sh": {`"http://127.0.0.1:${MCP_PORT}/healthz"`},
		} {
			for _, want := range wants {
				if !strings.Contains(byPath[path], want) {
					t.Errorf("max_connections %d: %s lacks %q", c.cfg.MCP.MaxConnections, path, want)
				}
			}
		}
	}
	apiOnly, err := ParseConfig([]byte(baseConfig))
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(apiOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Path == "api/cmd/reports-api/main.go" && strings.Contains(string(f.Data), "mcpMaxConnections") {
			t.Error("main.go caps an MCP listener the tenant does not have")
		}
	}
}

func TestMaxConnectionsRefusedWithoutMCPOrNegative(t *testing.T) {
	for _, c := range []struct{ config, want string }{
		{baseConfig + "mcp: {max_connections: 2}\n", "mcp.max_connections is set but parts has no mcp"},
		{mcpConfig + "mcp: {max_connections: -1}\n", "mcp.max_connections -1 must be 0 (no cap) or more"},
		{mcpConfig + "mcp: {max_conections: 2}\n", "field max_conections not found"},
	} {
		if _, err := ParseConfig([]byte(c.config)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error containing %q", c.config, err, c.want)
		}
	}
	for _, ok := range []string{mcpConfig + "mcp: {max_connections: 0}\n", mcpConfig + "mcp: {max_connections: 200}\n"} {
		if _, err := ParseConfig([]byte(ok)); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
}

var mcpSSOConfig = strings.Replace(mcpConfig, "identity: [local]", "identity: [sso]", 1)

// TestAdvertisedScopesRefused: mcp.advertised_scopes needs the mcp part and sso, and each must be a new scope-token.
func TestAdvertisedScopesRefused(t *testing.T) {
	sso := strings.Replace(baseConfig, "identity: [local]", "identity: [sso]", 1)
	for _, c := range []struct{ config, want string }{
		{sso + "mcp: {advertised_scopes: [openid]}\n", "mcp.advertised_scopes is set but parts has no mcp"},
		{mcpConfig + "mcp: {advertised_scopes: [openid]}\n", "mcp.advertised_scopes needs sso among identity"},
		{mcpSSOConfig + "mcp: {advertised_scopes: [reports]}\n", `mcp.advertised_scopes "reports" repeats the tenant's scope`},
		{mcpSSOConfig + "mcp: {advertised_scopes: [" + mcp.GroupsScope + "]}\n", `mcp.advertised_scopes "groups" repeats the groups scope`},
		{mcpSSOConfig + "mcp: {advertised_scopes: [openid, profile, openid]}\n", `mcp.advertised_scopes "openid" is listed twice`},
		{mcpSSOConfig + "mcp: {advertised_scopes: [\"a b\"]}\n", `mcp.advertised_scopes "a b" must be an RFC 6749 scope-token`},
		{mcpSSOConfig + "mcp: {advertised_scopes: ['a\"b']}\n", `mcp.advertised_scopes "a\"b" must be an RFC 6749 scope-token`},
		{mcpSSOConfig + "mcp: {advertised_scopes: [\"\"]}\n", `mcp.advertised_scopes "" must be an RFC 6749 scope-token`},
	} {
		if _, err := ParseConfig([]byte(c.config)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error containing %q", c.config, err, c.want)
		}
	}
	for _, ok := range []string{
		mcpSSOConfig + "mcp: {advertised_scopes: [openid, profile]}\n",
		strings.Replace(mcpSSOConfig, "identity: [sso]", "identity: [local, sso]", 1) + "mcp: {advertised_scopes: [openid]}\n",
		mcpConfig + "mcp: {advertised_scopes: []}\n",
	} {
		if _, err := ParseConfig([]byte(ok)); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
}

// TestAdvertisedScopeRepeatingARoleScopeFailsCheck: a scope RolesFile declares cannot also be advertised.
func TestAdvertisedScopeRepeatingARoleScopeFailsCheck(t *testing.T) {
	dir := newRepo(t, mcpSSOConfig+"mcp: {advertised_scopes: [openid, items.read]}\n")
	problems, err := Check(dir)
	want := RolesFile + `: scope "items.read" is also in mcp.advertised_scopes; advertise only scopes it does not declare`
	if err != nil || !slices.Contains(problems, want) {
		t.Fatalf("problems %v, err %v; want %q", problems, err, want)
	}
	if problems, err := Check(newRepo(t, mcpSSOConfig+"mcp: {advertised_scopes: [openid, profile]}\n")); err != nil || len(problems) > 0 {
		t.Fatalf("[openid, profile]: problems %v, err %v", problems, err)
	}
}

// TestAdvertisedScopesWired: main.go passes them to mcp.NewGuard, and without them renders the call as before.
func TestAdvertisedScopesWired(t *testing.T) {
	for config, want := range map[string]string{
		"api-mcp-sso-scopes.yaml": `mcp.NewGuard(identitySources, s, accounts, db, roles, "hooks", log, mcp.WithAdvertisedScopes("openid", "profile"))` + "\n",
		"api-mcp-sso.yaml":        `mcp.NewGuard(identitySources, s, accounts, db, roles, "hooks", log)` + "\n",
	} {
		b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", config))
		if err != nil {
			t.Fatal(err)
		}
		main := rendered(t, string(b))["api/cmd/hooks-api/main.go"]
		if !bytes.Contains(main, []byte(want)) {
			t.Errorf("%s: main.go lacks %q", config, want)
		}
	}
}

// TestWireAndServerNameRefused: mcp.wire is connect or compat, server_name goes with compat only, and both need mcp.
func TestWireAndServerNameRefused(t *testing.T) {
	for _, c := range []struct{ config, want string }{
		{baseConfig + "mcp: {wire: connect}\n", "mcp.wire is set but parts has no mcp"},
		{baseConfig + "mcp: {wire: compat, server_name: reports-mcp}\n", "mcp.server_name is set but parts has no mcp"},
		{mcpConfig + "mcp: {wire: grpc}\n", `unknown mcp.wire "grpc"; use one of [connect compat]`},
		{mcpConfig + "mcp: {wire: compat}\n", "mcp.server_name is required with mcp.wire compat"},
		{mcpConfig + "mcp: {server_name: reports-mcp}\n", "mcp.server_name is only for mcp.wire compat"},
		{mcpConfig + "mcp: {wire: connect, server_name: reports-mcp}\n", "mcp.server_name is only for mcp.wire compat"},
	} {
		if _, err := ParseConfig([]byte(c.config)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error containing %q", c.config, err, c.want)
		}
	}
	for _, ok := range []string{mcpConfig + "mcp: {wire: connect}\n", mcpConfig + "mcp: {wire: compat, server_name: reports-mcp}\n"} {
		if _, err := ParseConfig([]byte(ok)); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
}

// TestCompatReachesBufGen: mcp.wire compat passes mcp_wire=compat to protoc-gen-tenantkit, whose tool list then carries
// the compat schemas; connect, the default, renders buf.gen.yaml as before.
// TestCompatReachesMainGo: only mcp.wire compat serves the compat wire, named by server_name, its refusal and
// /healthz bytes, and its cap counting open connections.
func TestCompatReachesMainGo(t *testing.T) {
	main := string(rendered(t, mcpConfig+"mcp: {wire: compat, server_name: reports-mcp}\n")[filepath.Join("api", "cmd", "reports-api", "main.go")])
	for _, want := range []string{"guard.Compat = true\n", `mcp.NewServer(tools, mcp.ConnectDispatcher(mux), mcp.WithCompat(mcp.Compat{ServerName: "reports-mcp"}))`,
		"\tmcp.ConnectionCap(servers[len(servers)-1], mcpMaxConnections)\n"} {
		if !strings.Contains(main, want) {
			t.Errorf("main.go lacks %q", want)
		}
	}
	for _, cfg := range []string{mcpConfig, mcpConfig + "mcp: {wire: connect}\n"} {
		if b := rendered(t, cfg)[filepath.Join("api", "cmd", "reports-api", "main.go")]; bytes.Contains(b, []byte("Compat")) || bytes.Contains(b, []byte("ConnectionCap")) {
			t.Errorf("%q: main.go serves the compat wire", cfg)
		}
	}
}

func TestCompatReachesBufGen(t *testing.T) {
	const opt = "opt: [module=github.com/example/reports, mcp_wire=compat]\n"
	tree := snapshot(t, newRepo(t, mcpConfig+"mcp: {wire: compat, server_name: reports-mcp}\n"))
	if !strings.Contains(tree["buf.gen.yaml"].data, "  - local: protoc-gen-tenantkit\n    out: .\n    "+opt) {
		t.Fatalf("buf.gen.yaml does not pass mcp_wire=compat:\n%s", tree["buf.gen.yaml"].data)
	}
	tools, err := mcp.LoadTools([]byte(tree[filepath.Join("gen", "reports", "v1", "mcp_tools.gen.json")].data))
	if err != nil || len(tools) != 1 || len(tools[0].OutputSchema) == 0 || len(tools[0].Fields) == 0 ||
		!bytes.Contains(tools[0].InputSchema, []byte(`"list_itemsArguments"`)) {
		t.Fatalf("compat tools %+v, err %v", tools, err)
	}
	for _, cfg := range []string{mcpConfig, mcpConfig + "mcp: {wire: connect}\n"} {
		if b := rendered(t, cfg)["buf.gen.yaml"]; bytes.Contains(b, []byte("mcp_wire")) {
			t.Errorf("%q: buf.gen.yaml passes mcp_wire:\n%s", cfg, b)
		}
	}
}
