package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A tenant listener reaches EXPOSE, main.go's start-up check, the tenant's listeners.go and the smoke test (spec
// 2026-12-09 G2).
func TestListenersReachEXPOSEAndMain(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-local-listener.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Listeners["alpha"] = 9100
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]File{}
	for _, f := range files {
		byPath[f.Path] = f
	}
	for path, wants := range map[string][]string{
		"api/cmd/" + cfg.Name + "-api/main.go": {`var tenantListeners = map[string]int{"alpha": 9100, "probe": 9101}`},
		"api/Dockerfile":                       {"EXPOSE 8080 9100 9101\n"},
		"api/internal/listeners/listeners.go": {`{Name: "alpha", Port: 9100, Handler: http.NotFoundHandler()}`,
			`{Name: "probe", Port: 9101, Handler: http.NotFoundHandler()}`},
		"scripts/smoke.sh": {`"listener":"alpha"`, `"listener":"probe"`},
	} {
		f, ok := byPath[path]
		if !ok {
			t.Errorf("%s is not rendered", path)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(string(f.Data), want) {
				t.Errorf("%s lacks %q", path, want)
			}
		}
	}
	if f := byPath["api/internal/listeners/listeners.go"]; f.Owner != Tenant {
		t.Error("api/internal/listeners/listeners.go is not tenant-owned")
	}
	if strings.Contains(string(byPath["api/cmd/"+cfg.Name+"-api/main_test.go"].Data), "TestNoListenerByDefault") {
		t.Error("main_test.go asserts no listener for a tenant that lists some")
	}
}

func TestListenersAreRefusedOutOfRangeTwiceOrBadlyNamed(t *testing.T) {
	base := "kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\nimage: {registry: ghcr.io/example}\n" +
		"store: sqlite\nidentity: [local]\nacl: {resource_grants: false}\nservice_auth: token\nexposure: private\n"
	for _, c := range []struct{ extra, want string }{
		{"parts: [api]\nlisteners: {probe: 25}\n", "listeners.probe 25 must be between 1024 and 65535"},
		{"parts: [api]\nlisteners: {probe: 70000}\n", "listeners.probe 70000 must be between 1024 and 65535"},
		{"parts: [api]\nlisteners: {Probe: 9101}\n", `listeners: name "Probe" must match`},
		{"parts: [api]\nlisteners: {probe_1: 9101}\n", `listeners: name "probe_1" must match`},
		{"parts: [api]\nlisteners: {probe-: 9101}\n", `listeners: name "probe-" must match`},
		{"parts: [api]\nlisteners: {9probe: 9101}\n", `listeners: name "9probe" must match`},
		{"parts: [api]\nlisteners: {" + strings.Repeat("p", 33) + ": 9101}\n", "be at most 32 characters"},
		{"parts: [api]\nlisteners: {alpha: 9101, beta: 9101}\n", "listeners.alpha and listeners.beta are both 9101"},
		{"parts: [api]\nlisteners: {probe: 8080}\n", "ports.api and listeners.probe are both 8080"},
		{"parts: [api]\nports: {api: 9080}\nlisteners: {probe: 9080}\n", "ports.api and listeners.probe are both 9080"},
		{"parts: [api, mcp]\nlisteners: {probe: 8081}\n", "ports.mcp and listeners.probe are both 8081"},
		{"parts: [api, ui]\nports: {ui: 9300}\nlisteners: {probe: 9300}\n", "ports.ui and listeners.probe are both 9300"},
		{"parts: [api]\nlisteners: [probe]\n", "cannot unmarshal !!seq into map[string]int"},
	} {
		_, err := ParseConfig([]byte(base + c.extra))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error containing %q", c.extra, err, c.want)
		}
	}
	for _, ok := range []string{
		"parts: [api]\nlisteners: {probe: 8081, ui-ish: 3000}\n",
		"parts: [api, ui, mcp]\nports: {api: 9080, mcp: 9181, ui: 9300}\nlisteners: {probe: 8080, mail-relay: 2525}\n",
	} {
		if _, err := ParseConfig([]byte(base + ok)); err != nil {
			t.Errorf("%q refused: %v", ok, err)
		}
	}
}
