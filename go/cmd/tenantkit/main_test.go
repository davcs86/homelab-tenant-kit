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

// TestRolesServiceClassesCommand: tenantkit roles service-classes prints the classes api/acl/roles.yaml declares under
// service_classes, sorted, one per line, from any directory inside the repository, so the kit's smoke and end-to-end
// scripts give each a throwaway SERVICE_KEYS entry (owner decision 2026-12-11). A role set without classes prints
// nothing; one the API would refuse, a missing file and a bad invocation are refused.
func TestRolesServiceClassesCommand(t *testing.T) {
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
	const rolesPath = "api/acl/roles.yaml"
	var generated []byte
	for _, f := range files {
		if f.Path == rolesPath {
			generated = f.Data
		}
	}
	if generated == nil {
		t.Fatalf("%s is not rendered", rolesPath)
	}
	path := filepath.Join(dir, filepath.FromSlash(rolesPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "scripts"))
	classes := func(args ...string) (string, error) {
		var out, errOut bytes.Buffer
		err := run(context.Background(), append([]string{"roles"}, args...), &out, &errOut)
		return out.String(), err
	}
	if _, err := classes("service-classes"); err == nil || !strings.Contains(err.Error(), "roles.yaml") {
		t.Errorf("without %s: got %v, want a refusal naming it", rolesPath, err)
	}
	for _, c := range []struct{ name, roles, want string }{
		{"the generated role set", string(generated), ""},
		{"two classes", string(generated) + "service_classes:\n  smtp-relay: [item:write]\n  app: [item:read]\n", "app\nsmtp-relay\n"},
		{"an empty section", string(generated) + "service_classes: {}\n", ""},
	} {
		if err := os.WriteFile(path, []byte(c.roles), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := classes("service-classes"); err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	for name, roles := range map[string]string{
		"the kit's own caller as a class": string(generated) + "service_classes:\n  internal: [item:read]\n",
		"an unknown section":              string(generated) + "service_class:\n  app: [item:read]\n",
		"a malformed class name":          string(generated) + "service_classes:\n  App: [item:read]\n",
	} {
		if err := os.WriteFile(path, []byte(roles), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := classes("service-classes"); err == nil || got != "" {
			t.Errorf("%s: got %q, %v; want a refusal and no output", name, got, err)
		}
	}
	for _, args := range [][]string{{}, {"classes"}, {"service-classes", "app"}, {"roles"}} {
		if _, err := classes(args...); !errors.Is(err, errUsage) {
			t.Errorf("roles %v: got %v, want the usage error", args, err)
		}
	}
}
