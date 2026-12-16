package scaffold

import (
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// TenantWorkflowFile is the tenant's own CI (kit v1.4.2): a reusable workflow ci.yml calls, so CI Gate covers its jobs.
const TenantWorkflowFile = ".github/workflows/tenant.yml"

// tenantWorkflowProblems names what keeps ci.yml from calling the tenant's workflow: the file is missing, or it is not
// a reusable workflow with a job.
func tenantWorkflowProblems(dir string) []string {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(TenantWorkflowFile)))
	if err != nil {
		return []string{TenantWorkflowFile + ": missing; ci.yml calls it (tenantkit upgrade writes the default)"}
	}
	if problem := reusableWorkflowProblem(b); problem != "" {
		return []string{TenantWorkflowFile + ": " + problem}
	}
	return nil
}

// reusableWorkflowProblem describes why b is not a workflow another one can call, or returns "".
func reusableWorkflowProblem(b []byte) string {
	var w struct {
		On   yaml.Node      `yaml:"on"`
		Jobs map[string]any `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &w); err != nil {
		return "not YAML: " + err.Error()
	}
	called := false
	switch w.On.Kind {
	case yaml.ScalarNode:
		called = w.On.Value == "workflow_call"
	case yaml.SequenceNode:
		for _, n := range w.On.Content {
			called = called || n.Value == "workflow_call"
		}
	case yaml.MappingNode:
		for i := 0; i < len(w.On.Content); i += 2 {
			called = called || w.On.Content[i].Value == "workflow_call"
		}
	}
	switch {
	case !called:
		return "must be a reusable workflow, with on: workflow_call, since ci.yml calls it"
	case len(w.Jobs) == 0:
		return "has no jobs; a reusable workflow needs one (the default's is a no-op)"
	}
	return ""
}
