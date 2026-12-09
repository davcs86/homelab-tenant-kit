package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A non-default port reaches every place the default was written (spec 2026-12-09 G1).
func TestPortsReachEveryWiring(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-ui-mcp-local-ports.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = string(f.Data)
	}
	for path, wants := range map[string][]string{
		"api/cmd/" + cfg.Name + "-api/main.go": {`listenAddr        = ":9080"`, `mcpListenAddr = ":9181"`},
		"api/Dockerfile":                       {"EXPOSE 9080 9181"},
		"platform-tenant.yml":                  {`API_BASE_URL: "http://${service.api.host}:9080"`, "port: 9181", "port: 9300"},
		"ui/Dockerfile":                        {"PORT=9300", "EXPOSE 9300"},
		"scripts/smoke.sh":                     {`-p "127.0.0.1:${PORT}:9080"`, `-p "127.0.0.1:${MCP_PORT}:9181"`},
		"scripts/ui-e2e.sh":                    {`API_URL="http://127.0.0.1:9080"`},
		"scripts/ui-smoke.sh":                  {`-p "127.0.0.1:${PORT}:9300"`},
	} {
		got, ok := byPath[path]
		if !ok {
			t.Errorf("%s is not rendered", path)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s lacks %q", path, want)
			}
		}
		for _, old := range []string{":8080", ":8081", "PORT=3000", "port: 3000"} {
			if strings.Contains(got, old) {
				t.Errorf("%s still holds the default %q", path, old)
			}
		}
	}
}

func TestPortsAreRefusedOutOfRangeTwiceOrWithoutTheirPart(t *testing.T) {
	base := "kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\nimage: {registry: ghcr.io/example}\n" +
		"store: sqlite\nidentity: [local]\nacl: {resource_grants: false}\nservice_auth: token\nexposure: private\n"
	for _, c := range []struct{ extra, want string }{
		{"parts: [api]\nports: {api: 80}\n", "ports.api 80 must be between 1024 and 65535"},
		{"parts: [api]\nports: {api: 70000}\n", "ports.api 70000 must be between 1024 and 65535"},
		{"parts: [api]\nports: {mcp: 9181}\n", "ports.mcp is set but parts has no mcp"},
		{"parts: [api]\nports: {ui: 9300}\n", "ports.ui is set but parts has no ui"},
		{"parts: [api, mcp]\nports: {api: 8081}\n", "ports.api and ports.mcp are both 8081"},
		{"parts: [api, ui, mcp]\nports: {mcp: 9000, ui: 9000}\n", "ports.mcp and ports.ui are both 9000"},
	} {
		_, err := ParseConfig([]byte(base + c.extra))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error containing %q", c.extra, err, c.want)
		}
	}
	if _, err := ParseConfig([]byte(base + "parts: [api, ui, mcp]\nports: {api: 9080, mcp: 9181, ui: 9300}\n")); err != nil {
		t.Errorf("valid ports refused: %v", err)
	}
}
