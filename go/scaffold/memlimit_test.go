package scaffold

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestCheckAcceptsTenantUIMemLimit: check takes any UI mem_limit the platform schema accepts (spec 2026-12-09 G15,
// OQ-16), not only the snippet's 128m, and still refuses a missing or malformed one.
func TestCheckAcceptsTenantUIMemLimit(t *testing.T) {
	dir := newRepo(t, uiConfig)
	path := filepath.Join(dir, ManifestFile)
	skeleton, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(skeleton, []byte("    mem_limit: 128m\n")) != 1 {
		t.Fatalf("the skeleton does not hold the UI's mem_limit: 128m once:\n%s", skeleton)
	}
	const problem = ManifestFile + ": part ui needs services.ui.mem_limit, a size the platform schema accepts (^[0-9]+[kmg]$; 128m by default)"
	for _, c := range []struct {
		line string
		ok   bool
	}{
		{"    mem_limit: 128m\n", true},
		{"    mem_limit: 192m\n", true},
		{"    mem_limit: 1g\n", true},
		{"    mem_limit: 65536k\n", true},
		{"", false},
		{"    mem_limit: 0\n", false},
		{"    mem_limit: 12x\n", false},
		{"    mem_limit: 128M\n", false},
		{"    mem_limit: \"\"\n", false},
		{"    mem_limit: [128m]\n", false},
	} {
		edited := bytes.Replace(skeleton, []byte("    mem_limit: 128m\n"), []byte(c.line), 1)
		if err := os.WriteFile(path, edited, 0o644); err != nil {
			t.Fatal(err)
		}
		problems, err := Check(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := slices.Contains(problems, problem); got == c.ok {
			t.Errorf("ui mem_limit line %q: problems %v; want the mem_limit problem %v", c.line, problems, !c.ok)
		}
		if c.ok && len(problems) > 0 {
			t.Errorf("ui mem_limit line %q: problems %v, want none", c.line, problems)
		}
	}
}

// TestManifestMemLimit: ManifestMemLimit reads services.<service>.mem_limit from platform-tenant.yml, so the smokes
// run at the tenant's own limit; a missing or malformed one is refused.
func TestManifestMemLimit(t *testing.T) {
	dir := newRepo(t, uiConfig)
	for service, want := range map[string]string{"api": "96m", "ui": "128m"} {
		if got, err := ManifestMemLimit(dir, service); err != nil || got != want {
			t.Errorf("a skeleton's %s mem_limit: got %q, %v; want %q", service, got, err, want)
		}
	}
	path := filepath.Join(dir, ManifestFile)
	skeleton, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string]string{
		"    mem_limit: 128m\n": "128m",
		"    mem_limit: 2g\n":   "2g",
		"":                      "platform-tenant.yml: services.api.mem_limit is missing",
		"    mem_limit: 0\n":    "platform-tenant.yml: services.api.mem_limit is not a size the platform schema accepts (^[0-9]+[kmg]$)",
		"    mem_limit: 12x\n":  "platform-tenant.yml: services.api.mem_limit is not a size the platform schema accepts (^[0-9]+[kmg]$)",
	} {
		if err := os.WriteFile(path, bytes.Replace(skeleton, []byte("    mem_limit: 96m\n"), []byte(line), 1), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := ManifestMemLimit(dir, "api")
		if strings.HasPrefix(want, ManifestFile) {
			if err == nil || err.Error() != want {
				t.Errorf("api mem_limit line %q: got %q, %v; want the error %q", line, got, err, want)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("api mem_limit line %q: got %q, %v; want %q", line, got, err, want)
		}
	}
	if _, err := ManifestMemLimit(dir, "db"); err == nil || err.Error() != "platform-tenant.yml: services.db.mem_limit is missing" {
		t.Errorf("an unknown service: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := ManifestMemLimit(dir, "api"); err == nil {
		t.Error("a missing platform-tenant.yml gave no error")
	}
}

// workflowStep is a step of a GitHub Actions job.
type workflowStep struct {
	Uses string `yaml:"uses"`
	Run  string `yaml:"run"`
}

// memoryLiteral is a docker --memory flag with a fixed size.
var memoryLiteral = regexp.MustCompile(`--memory[ =]+"?[0-9]+[kmgKMG]?\b`)

// TestSmokeUsesManifestMemLimit: the API and UI smokes run at the manifest's mem_limit (spec 2026-12-09 G15, OQ-15),
// read with go tool tenantkit manifest mem-limit, and hold no size of their own; the image job that runs them sets up
// Go; a read that fails stops the smoke before any container starts.
func TestSmokeUsesManifestMemLimit(t *testing.T) {
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		files := rendered(t, string(b))
		scripts := map[string]string{"scripts/smoke.sh": "api"}
		if slices.Contains(cfg.Parts, "ui") {
			scripts["scripts/ui-smoke.sh"] = "ui"
		}
		for path, service := range scripts {
			script := string(files[path])
			if !strings.Contains(script, "go tool tenantkit manifest mem-limit "+service+")") {
				t.Errorf("%s: %s does not read services.%s.mem_limit", name, path, service)
			}
			if m := memoryLiteral.FindString(script); m != "" {
				t.Errorf("%s: %s holds a size of its own: %s", name, path, m)
			}
			for _, size := range []string{"96m", "128m"} {
				if strings.Contains(script, size) {
					t.Errorf("%s: %s names the skeleton's %s", name, path, size)
				}
			}
		}
		var ci struct {
			Jobs map[string]struct {
				Steps []workflowStep `yaml:"steps"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(files[".github/workflows/ci.yml"], &ci); err != nil {
			t.Fatalf("%s: ci.yml: %v", name, err)
		}
		steps := ci.Jobs["image"].Steps
		goAt := slices.IndexFunc(steps, func(s workflowStep) bool { return strings.HasPrefix(s.Uses, "actions/setup-go@") })
		smokeAt := slices.IndexFunc(steps, func(s workflowStep) bool { return strings.HasPrefix(s.Run, "scripts/smoke.sh ") })
		if goAt < 0 || smokeAt < 0 || goAt > smokeAt {
			t.Errorf("%s: the image job does not set up Go before the smoke (setup-go at %d, smoke at %d)", name, goAt, smokeAt)
		}
	}

	contract := rendered(t, mcpConfig)["scripts/smoke-contract.sh"]
	stdout, stderr, log, err := runSmoke(t, mcpConfig, contract, "API_MEM_LIMIT=192m")
	if err != nil {
		t.Fatalf("smoke: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
	}
	runs := 0
	for line := range strings.Lines(log) {
		if !strings.HasPrefix(line, "docker run ") || strings.Contains(line, " postgres") {
			continue
		}
		runs++
		if !strings.Contains(line, "--memory 192m ") {
			t.Errorf("a docker run of the API image is not at the manifest's 192m: %s", line)
		}
	}
	if runs == 0 {
		t.Fatalf("the smoke ran no container:\n%s", log)
	}
	if !strings.Contains(stdout, "PASS within 192m\n") {
		t.Errorf("the smoke does not report the manifest's limit:\n%s", stdout)
	}
	stdout, stderr, log, err = runSmoke(t, mcpConfig, contract, "MEM_LIMIT_FAIL=1")
	if err == nil || !strings.Contains(stderr, "FAIL manifest: services.api.mem_limit") || log != "" || stdout != "" {
		t.Errorf("a failed read: err %v, stderr %q, calls %q, stdout %q; want a refusal before any container", err, stderr, log, stdout)
	}

	for _, c := range []struct {
		env, want string
		ok        bool
	}{{"UI_MEM_LIMIT=256m", "--memory 256m ", true}, {"MEM_LIMIT_FAIL=1", "FAIL manifest: services.ui.mem_limit", false}} {
		stdout, stderr, log, err := runUISmoke(t, uiConfig, c.env)
		switch {
		case c.ok && err != nil:
			t.Errorf("ui smoke with %s: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", c.env, err, stdout, stderr, log)
		case c.ok && !strings.Contains(log, c.want):
			t.Errorf("ui smoke with %s: the UI container is not run with %q:\n%s", c.env, c.want, log)
		case !c.ok && (err == nil || !strings.Contains(stderr, c.want) || strings.Contains(log, "docker run")):
			t.Errorf("ui smoke with %s: err %v, stderr %q, calls %q; want %q before any container", c.env, err, stderr, log, c.want)
		}
	}
}

// uiSmokeStubs stand in for docker and curl so that scripts/ui-smoke.sh runs without an image, answering as a healthy
// UI without an API does; go is smokeStubs'.
var uiSmokeStubs = map[string]string{
	"docker": `echo "docker $*" >>"$LOG"
case "$1" in
inspect) echo 10001:10001 ;;
exec) case "$*" in *getuid*) printf 10001 ;; *) exit 1 ;; esac ;;
esac
`,
	"curl": `url=""
for a in "$@"; do case "$a" in http*) url=$a ;; esac; done
case "$url" in
*/healthz/api) printf 503 ;;
*) printf 200 ;;
esac
`,
	"go": smokeStubs["go"],
}

// runUISmoke runs config's rendered scripts/ui-smoke.sh against uiSmokeStubs with env added to its environment.
func runUISmoke(t *testing.T, config string, env ...string) (stdout, stderr, log string, err error) {
	t.Helper()
	dir := t.TempDir()
	bin, scripts := filepath.Join(dir, "bin"), filepath.Join(dir, "scripts")
	for _, d := range []string{bin, scripts} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range uiSmokeStubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/usr/bin/env bash\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(scripts, "ui-smoke.sh"), rendered(t, config)["scripts/ui-smoke.sh"], 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "log")
	cmd := exec.Command("bash", "scripts/ui-smoke.sh", "smoke-ui-image")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG="+logPath)
	cmd.Env = append(cmd.Env, env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	l, _ := os.ReadFile(logPath)
	return o.String(), e.String(), string(l), err
}
