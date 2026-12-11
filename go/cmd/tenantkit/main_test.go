package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/davcs86/homelab-tenant-kit/go/scaffold"
)

const memLimitConfig = "kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\nimage: {registry: ghcr.io/example}\n" +
	"parts: [api, ui]\nstore: sqlite\nidentity: [local]\nacl: {resource_grants: false}\nservice_auth: token\nexposure: private\n"

// TestManifestMemLimitCommand: tenantkit manifest mem-limit <service> prints services.<service>.mem_limit of the
// repository's platform-tenant.yml, from any directory inside it: 96m for a skeleton's API, the edited value after an
// edit; a missing value and a bad invocation are refused.
func TestManifestMemLimitCommand(t *testing.T) {
	cfg, err := scaffold.ParseConfig([]byte(memLimitConfig))
	if err != nil {
		t.Fatal(err)
	}
	files, err := scaffold.Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, scaffold.ConfigFile), []byte(memLimitConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	var skeleton []byte
	for _, f := range files {
		if f.Path == scaffold.ManifestFile {
			skeleton = f.Data
			if err := os.WriteFile(filepath.Join(dir, f.Path), f.Data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if skeleton == nil {
		t.Fatalf("%s is not rendered", scaffold.ManifestFile)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "scripts"))
	mem := func(args ...string) (string, error) {
		var out, errOut bytes.Buffer
		err := run(context.Background(), append([]string{"manifest"}, args...), &out, &errOut)
		return out.String(), err
	}
	for service, want := range map[string]string{"api": "96m\n", "ui": "128m\n"} {
		if got, err := mem("mem-limit", service); err != nil || got != want {
			t.Errorf("mem-limit %s: got %q, %v; want %q", service, got, err, want)
		}
	}
	path := filepath.Join(dir, scaffold.ManifestFile)
	if err := os.WriteFile(path, bytes.Replace(skeleton, []byte("    mem_limit: 96m\n"), []byte("    mem_limit: 128m\n"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := mem("mem-limit", "api"); err != nil || got != "128m\n" {
		t.Errorf("mem-limit api after an edit: got %q, %v; want 128m", got, err)
	}
	if err := os.WriteFile(path, bytes.Replace(skeleton, []byte("    mem_limit: 96m\n"), nil, 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := mem("mem-limit", "api"); err == nil || got != "" || !strings.Contains(err.Error(), "services.api.mem_limit is missing") {
		t.Errorf("mem-limit api without one: got %q, %v", got, err)
	}
	for _, args := range [][]string{{}, {"mem-limit"}, {"mem-limit", "api", "ui"}, {"size", "api"}} {
		if _, err := mem(args...); !errors.Is(err, errUsage) {
			t.Errorf("manifest %v: got %v, want the usage error", args, err)
		}
	}
}
