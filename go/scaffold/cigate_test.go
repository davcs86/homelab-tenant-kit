package scaffold

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// ciGateName is the status check a tenant's ruleset requires (owner decision 2026-12-16): one stable name, whatever
// jobs a configuration's ci.yml holds.
const ciGateName = "CI Gate"

// gateJobs is ci.yml's jobs with what the gate test reads of each.
type gateJobs struct {
	Jobs map[string]struct {
		Name        string    `yaml:"name"`
		If          string    `yaml:"if"`
		Needs       []string  `yaml:"needs"`
		Permissions yaml.Node `yaml:"permissions"`
		Steps       []ciStep  `yaml:"steps"`
	} `yaml:"jobs"`
}

func renderedGate(t *testing.T, config []byte) (gateJobs, string) {
	t.Helper()
	cfg, err := ParseConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(files, func(f File) bool { return f.Path == ".github/workflows/ci.yml" })
	if i < 0 {
		t.Fatal(".github/workflows/ci.yml is not rendered")
	}
	var w gateJobs
	if err := yaml.Unmarshal(files[i].Data, &w); err != nil {
		t.Fatalf("ci.yml: %v", err)
	}
	return w, string(files[i].Data)
}

// TestCIGateNeedsEveryJob (kit v1.4.2, owner decision 2026-12-16): every covering configuration's ci.yml has one job
// named CI Gate that needs every other job of the file, runs whatever they did (if: always()), holds no permission and
// reads no secret, and whose one step is the gate script. A job added to ci.yml and left out of the gate's needs fails
// here.
func TestCIGateNeedsEveryJob(t *testing.T) {
	for name, b := range coveringSet(t) {
		t.Run(name, func(t *testing.T) {
			w, _ := renderedGate(t, b)
			var gate string
			var others []string
			for id, job := range w.Jobs {
				if job.Name == ciGateName {
					if gate != "" {
						t.Fatalf("jobs %s and %s are both named %q", gate, id, ciGateName)
					}
					gate = id
					continue
				}
				others = append(others, id)
			}
			if gate == "" {
				t.Fatalf("no job is named %q", ciGateName)
			}
			job := w.Jobs[gate]
			slices.Sort(others)
			if needs := slices.Sorted(slices.Values(job.Needs)); !slices.Equal(needs, others) {
				t.Errorf("the gate needs %v, want every other job: %v", needs, others)
			}
			if job.If != "always()" {
				t.Errorf("the gate runs if %q, want always()", job.If)
			}
			if job.Permissions.Kind != yaml.MappingNode || len(job.Permissions.Content) != 0 {
				t.Errorf("the gate's permissions are not {}")
			}
			if len(job.Steps) != 1 || !strings.Contains(job.Steps[0].Run, "RESULTS") {
				t.Fatalf("the gate has %d steps, want the one gate script", len(job.Steps))
			}
			out, err := yaml.Marshal(job.Steps)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(out), "secrets.") {
				t.Error("the gate reads a secret")
			}
		})
	}
}

// TestCIGateScript runs the gate's step as Actions runs it, on needs results: it passes only when every needed job
// succeeded; a failure, a cancellation or a skip fails it, naming each job that did not succeed. A skip counts as a
// failure: every job in ci.yml runs on every event the workflow runs on, so a skipped job is one whose own needs did
// not succeed, or one a condition kept from running, and the gate does not take either as a pass.
func TestCIGateScript(t *testing.T) {
	w, _ := renderedGate(t, []byte(uiConfig))
	var run string
	for _, job := range w.Jobs {
		if job.Name == ciGateName && len(job.Steps) == 1 {
			run = job.Steps[0].Run
		}
	}
	if run == "" {
		t.Fatalf("no %q job with one step", ciGateName)
	}
	script := filepath.Join(t.TempDir(), "gate.sh")
	if err := os.WriteFile(script, []byte(run), 0o644); err != nil {
		t.Fatal(err)
	}
	gate := func(results string) (string, error) {
		cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", script)
		cmd.Env = append(os.Environ(), "RESULTS="+results)
		b, err := cmd.CombinedOutput()
		return string(b), err
	}
	job := func(result string) string { return `{"result":"` + result + `","outputs":{}}` }
	all := func(api, image string) string {
		return `{"contracts":` + job("success") + `,"api":` + job(api) + `,"ui":` + job("success") + `,"image":` + job(image) + `}`
	}
	if out, err := gate(all("success", "success")); err != nil {
		t.Fatalf("every job succeeded, the gate failed: %v\n%s", err, out)
	}
	for _, c := range []struct{ name, results, want string }{
		{"a failure, its dependent skipped", all("failure", "skipped"), "api: failure"},
		{"a cancellation", all("cancelled", "skipped"), "api: cancelled"},
		{"a skip on its own", all("success", "skipped"), "image: skipped"},
		{"no job at all", `{}`, "needs no job"},
		{"a result it does not know", all("success", "neutral"), "image: neutral"},
	} {
		out, err := gate(c.results)
		if err == nil || !strings.Contains(out, c.want) {
			t.Errorf("%s: err %v, output %q, want a failure naming %q", c.name, err, out, c.want)
		}
	}
	if out, _ := gate(all("failure", "skipped")); !strings.Contains(out, "image: skipped") {
		t.Errorf("the gate names only some jobs that did not succeed: %q", out)
	}
}

// TestCICancelsSupersededPRRuns (kit v1.4.2, owner decision 2026-12-16): every covering configuration's ci.yml runs one
// run per pull request at a time, a new push cancelling the one before it; a push to main is grouped by its own commit,
// so it never cancels another run and is never cancelled.
func TestCICancelsSupersededPRRuns(t *testing.T) {
	for name, b := range coveringSet(t) {
		t.Run(name, func(t *testing.T) {
			_, src := renderedGate(t, b)
			var w struct {
				Concurrency struct {
					Group            string `yaml:"group"`
					CancelInProgress string `yaml:"cancel-in-progress"`
				} `yaml:"concurrency"`
			}
			if err := yaml.Unmarshal([]byte(src), &w); err != nil {
				t.Fatal(err)
			}
			if want := "${{ github.workflow }}-${{ github.event.pull_request.number || github.sha }}"; w.Concurrency.Group != want {
				t.Errorf("concurrency.group %q, want %q", w.Concurrency.Group, want)
			}
			if want := "${{ github.event_name == 'pull_request' }}"; w.Concurrency.CancelInProgress != want {
				t.Errorf("concurrency.cancel-in-progress %q, want %q", w.Concurrency.CancelInProgress, want)
			}
		})
	}
}
