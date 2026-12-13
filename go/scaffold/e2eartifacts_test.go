package scaffold

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// e2eStep is the part of a generated workflow step these tests read.
type e2eStep struct {
	Name string            `yaml:"name"`
	If   string            `yaml:"if"`
	Uses string            `yaml:"uses"`
	Run  string            `yaml:"run"`
	Env  map[string]string `yaml:"env"`
	With map[string]string `yaml:"with"`
}

// TestUIE2EKeepsTheFailedRunsArtifacts: when the end-to-end tests fail, scripts/ui-e2e.sh copies the whole API, UI and
// build logs and Playwright's test-results (the failed test's screenshot) to E2E_ARTIFACTS, besides printing the end of
// each log as before; a run that passes, or one without E2E_ARTIFACTS, copies nothing. The generated CI sets
// E2E_ARTIFACTS on its end-to-end step and uploads it when the job fails, and Playwright takes a screenshot of each
// failed test only.
func TestUIE2EKeepsTheFailedRunsArtifacts(t *testing.T) {
	keep := filepath.Join(t.TempDir(), "e2e-failure")
	stdout, stderr, _, err := runE2E(t, uiConfig, "PLAYWRIGHT_FAIL=1", "E2E_ARTIFACTS="+keep)
	if err == nil {
		t.Fatalf("ui-e2e passed with a failing Playwright run\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
	api, rerr := os.ReadFile(filepath.Join(keep, "api.log"))
	if rerr != nil || !strings.Contains(string(api), "serve stub started") {
		t.Errorf("E2E_ARTIFACTS/api.log: %v, %q; want the API's whole log", rerr, api)
	}
	for _, name := range []string{"ui.log", "build.log", "test-results/overview-sent/test-failed-1.png"} {
		if _, err := os.Stat(filepath.Join(keep, name)); err != nil {
			t.Errorf("E2E_ARTIFACTS/%s: %v", name, err)
		}
	}
	if !strings.Contains(stderr, "== ") || !strings.Contains(stderr, "logs and test-results are in "+keep) {
		t.Errorf("the failed run does not print its logs' end and where the artifacts are:\n%s", stderr)
	}

	passed := filepath.Join(t.TempDir(), "e2e-failure")
	if stdout, stderr, _, err := runE2E(t, uiConfig, "E2E_ARTIFACTS="+passed); err != nil {
		t.Fatalf("ui-e2e: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	if _, err := os.Stat(passed); !os.IsNotExist(err) {
		t.Errorf("a run that passed made E2E_ARTIFACTS (%v)", err)
	}
	if _, stderr, _, err := runE2E(t, uiConfig, "PLAYWRIGHT_FAIL=1"); err == nil || strings.Contains(stderr, "test-results are in") {
		t.Errorf("without E2E_ARTIFACTS: err %v, stderr %q; want a failure that copies nothing", err, stderr)
	}

	files := rendered(t, uiConfig)
	if !strings.Contains(string(files["ui/playwright.config.ts"]), "screenshot: 'only-on-failure'") {
		t.Error("ui/playwright.config.ts does not take a screenshot of a failed test")
	}
	var ci struct {
		Jobs map[string]struct {
			Steps []e2eStep `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(files[".github/workflows/ci.yml"], &ci); err != nil {
		t.Fatalf("ci.yml: %v", err)
	}
	steps := ci.Jobs["ui"].Steps
	e2e := slices.IndexFunc(steps, func(s e2eStep) bool {
		return s.Run == "pnpm test:e2e"
	})
	if e2e < 0 || e2e+1 >= len(steps) {
		t.Fatalf("the ui job has no end-to-end step followed by another: %+v", steps)
	}
	dir := steps[e2e].Env["E2E_ARTIFACTS"]
	up := steps[e2e+1]
	if dir == "" || up.If != "failure()" || !strings.HasPrefix(up.Uses, "actions/upload-artifact@") || up.With["path"] != dir {
		t.Errorf("the end-to-end step sets E2E_ARTIFACTS %q and is followed by %+v; want an upload of it on failure", dir, up)
	}
}
