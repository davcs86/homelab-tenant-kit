package scaffold

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// tenantWorkflow is the tenant-owned reusable workflow v1.4.2 adds (owner decision 2026-12-16): ci.yml calls it, so
// CI Gate covers the tenant's own jobs.
const tenantWorkflow = ".github/workflows/tenant.yml"

// TestCICallsTheTenantWorkflow: every covering configuration renders the tenant-owned tenant.yml, a reusable workflow
// (on: workflow_call) with one no-op job, and a ci.yml whose job tenant calls it with contents: read and no secret;
// CI Gate needs that job (TestCIGateNeedsEveryJob holds the gate to every job).
func TestCICallsTheTenantWorkflow(t *testing.T) {
	for name, b := range coveringSet(t) {
		t.Run(name, func(t *testing.T) {
			cfg, err := ParseConfig(b)
			if err != nil {
				t.Fatal(err)
			}
			files, err := Render(cfg)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(files, func(f File) bool { return f.Path == tenantWorkflow })
			if i < 0 {
				t.Fatalf("%s is not rendered", tenantWorkflow)
			}
			if files[i].Owner != Tenant {
				t.Errorf("%s is kit-owned; it is the tenant's", tenantWorkflow)
			}
			if problem := reusableWorkflowProblem(files[i].Data); problem != "" {
				t.Errorf("%s: %s", tenantWorkflow, problem)
			}
			var called struct {
				Jobs map[string]struct {
					Steps []ciStep `yaml:"steps"`
				} `yaml:"jobs"`
			}
			if err := yaml.Unmarshal(files[i].Data, &called); err != nil || len(called.Jobs) != 1 {
				t.Errorf("%s holds %d jobs (%v), want the one no-op job", tenantWorkflow, len(called.Jobs), err)
			}
			var ci struct {
				Jobs map[string]map[string]any `yaml:"jobs"`
			}
			j := slices.IndexFunc(files, func(f File) bool { return f.Path == ".github/workflows/ci.yml" })
			if err := yaml.Unmarshal(files[j].Data, &ci); err != nil {
				t.Fatal(err)
			}
			job := ci.Jobs["tenant"]
			if job["uses"] != "./"+tenantWorkflow {
				t.Fatalf("ci.yml's job tenant uses %v, want ./%s", job["uses"], tenantWorkflow)
			}
			if _, ok := job["secrets"]; ok {
				t.Error("ci.yml passes secrets to the tenant's workflow")
			}
			if perms, _ := job["permissions"].(map[string]any); len(perms) != 1 || perms["contents"] != "read" {
				t.Errorf("the tenant job's permissions are %v, want contents: read", job["permissions"])
			}
		})
	}
}

// TestCheckNeedsTheTenantWorkflow: tenantkit check refuses a tenant without tenant.yml, or with one that is not a
// reusable workflow, since ci.yml calls it; on: given as a word, a list or a map with workflow_call passes.
func TestCheckNeedsTheTenantWorkflow(t *testing.T) {
	dir := newRepo(t, baseConfig)
	path := filepath.Join(dir, filepath.FromSlash(tenantWorkflow))
	problems := func() []string {
		t.Helper()
		p, err := Check(dir)
		if err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(p, func(s string) bool { return !strings.Contains(s, "tenant.yml") })
	}
	if p := problems(); len(p) != 0 {
		t.Fatalf("a new tenant: %v", p)
	}
	const job = "jobs:\n  mine:\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo mine\n"
	for _, on := range []string{"on: workflow_call\n", "on: [workflow_call, workflow_dispatch]\n",
		"on:\n  workflow_call:\n    inputs: {}\n"} {
		if err := os.WriteFile(path, []byte(on+job), 0o644); err != nil {
			t.Fatal(err)
		}
		if p := problems(); len(p) != 0 {
			t.Errorf("%q: %v", on, p)
		}
	}
	for _, c := range []struct{ body, want string }{
		{"on: [push]\n" + job, "on: workflow_call"},
		{"on:\n  pull_request: {}\n" + job, "on: workflow_call"},
		{"on: workflow_call\n", "no jobs"},
		{"on: [workflow_call\n", "not YAML"},
		{"on: workflow_call\nconcurrency: {group: x, cancel-in-progress: true}\n" + job, "concurrency"},
		{"on: workflow_call\njobs:\n  mine:\n    concurrency: mine\n    runs-on: ubuntu-24.04\n    steps:\n      - run: echo\n", "concurrency"},
	} {
		if err := os.WriteFile(path, []byte(c.body), 0o644); err != nil {
			t.Fatal(err)
		}
		if p := problems(); len(p) != 1 || !strings.Contains(p[0], c.want) {
			t.Errorf("%q: problems %v, want one naming %q", c.body, p, c.want)
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if p := problems(); len(p) != 1 || !strings.Contains(p[0], "missing") {
		t.Errorf("without tenant.yml: %v", p)
	}
}

// TestUpgradeAddsTenantWorkflowOnce: a tenant from before v1.4.2 gains the default tenant.yml, the bytes a new tenant
// gets, and the tenant's own edit survives the next upgrade.
func TestUpgradeAddsTenantWorkflowOnce(t *testing.T) {
	want, err := os.ReadFile(filepath.Join(newRepo(t, baseConfig), filepath.FromSlash(tenantWorkflow)))
	if err != nil {
		t.Fatal(err)
	}
	dir := tenantAt(t, "v1.4.1", map[string]string{tenantWorkflow: "", userCreatedHook: ""})
	if err := Upgrade(context.Background(), dir, "v1.4.2"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(tenantWorkflow)))
	if err != nil || string(got) != string(want) {
		t.Fatalf("upgrade from v1.4.1 added %q (%v), want a new tenant's", got, err)
	}
	edited := append(got, []byte("# the tenant's edit\n")...)
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(tenantWorkflow)), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v1.4.3"); err != nil {
		t.Fatal(err)
	}
	if again, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(tenantWorkflow))); err != nil || string(again) != string(edited) {
		t.Fatalf("a second upgrade rewrote tenant.yml: %v\n%s", err, again)
	}
}

// TestCIJobsAreBounded (plan 2026-12-21 task 2.9): in every covering configuration's ci.yml each job that runs steps
// has timeout-minutes, so a hung job holds a runner for that long and not GitHub's 360 minutes; the job that calls the
// tenant's workflow takes none, as GitHub allows none there.
func TestCIJobsAreBounded(t *testing.T) {
	for name, b := range coveringSet(t) {
		t.Run(name, func(t *testing.T) {
			_, text := renderedGate(t, b)
			var ci struct {
				Jobs map[string]map[string]any `yaml:"jobs"`
			}
			if err := yaml.Unmarshal([]byte(text), &ci); err != nil {
				t.Fatal(err)
			}
			for id, job := range ci.Jobs {
				minutes, bounded := job["timeout-minutes"].(int)
				switch _, calls := job["uses"]; {
				case calls && job["timeout-minutes"] != nil:
					t.Errorf("job %s calls a workflow and has timeout-minutes, which GitHub refuses", id)
				case !calls && (!bounded || minutes < 1 || minutes > 120):
					t.Errorf("job %s has timeout-minutes %v, want 1 to 120", id, job["timeout-minutes"])
				}
			}
		})
	}
}

// TestCIKeepsOnlyUbuntuAptSources (plan 2026-12-21 task 2.9): where ci.yml installs Playwright's system packages, the
// step before it sets aside the runner's third-party apt sources, one of which failing fails apt-get update and the
// job (the kit's scripts/ci-apt-ubuntu-only.sh, 2026-12-11). The step's script, run on a directory of sources, keeps
// Ubuntu's and moves the rest.
func TestCIKeepsOnlyUbuntuAptSources(t *testing.T) {
	for name, b := range coveringSet(t) {
		t.Run(name, func(t *testing.T) {
			w, _ := renderedGate(t, b)
			ui, ok := w.Jobs["ui"]
			if !ok {
				return
			}
			install := slices.IndexFunc(ui.Steps, func(s ciStep) bool { return strings.Contains(s.Run, "playwright install --with-deps") })
			if install < 1 {
				t.Fatalf("the ui job's Playwright install is step %d", install)
			}
			script := ui.Steps[install-1].Run
			if !strings.Contains(script, "/etc/apt/sources.list.d") {
				t.Fatalf("the step before the Playwright install does not touch apt's sources:\n%s", script)
			}
			dir := t.TempDir()
			for file, content := range map[string]string{
				"ubuntu.sources":      "URIs: mirror+file:/etc/apt/apt-mirrors.txt\n",
				"security.list":       "deb http://security.ubuntu.com/ubuntu noble-security main\n",
				"microsoft-prod.list": "deb https://packages.microsoft.com/ubuntu/24.04/prod noble main\n",
				"azure-cli.sources":   "URIs: https://packages.microsoft.com/repos/azure-cli/\n",
				"notes.txt":           "not a source\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			script = strings.ReplaceAll(strings.ReplaceAll(script, "/etc/apt/sources.list.d", dir), "sudo ", "")
			cmd := exec.Command("bash", "-e", "-o", "pipefail", "-c", script)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("the step: %v\n%s", err, out)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			var left []string
			for _, e := range entries {
				left = append(left, e.Name())
			}
			want := []string{"azure-cli.sources.disabled", "microsoft-prod.list.disabled", "notes.txt", "security.list", "ubuntu.sources"}
			if !slices.Equal(left, want) {
				t.Errorf("the step left %v, want %v", left, want)
			}
		})
	}
}
