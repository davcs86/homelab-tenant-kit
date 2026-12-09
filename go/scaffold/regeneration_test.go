package scaffold

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// allowedChange is one entry of testdata/v1.0.0/changes.yaml: a file whose v1.0.0 render may differ, and why.
type allowedChange struct {
	Path    string   `yaml:"path"`
	Configs []string `yaml:"configs"` // empty means every configuration
	Change  string   `yaml:"change"`  // modified, added or removed
	Reason  string   `yaml:"reason"`
}

// Every option keeps v1.0.0 behaviour by default (spec 2026-12-09 section 6): each covering configuration renders
// the bytes it rendered at v1.0.0, apart from the listed changes, and every listed change still happens.
func TestDefaultsRegenerateV100Unchanged(t *testing.T) {
	root := filepath.Join(kitPath, "..", "testdata")
	b, err := os.ReadFile(filepath.Join(root, "v1.0.0", "changes.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var allowed []allowedChange
	if err := yaml.Unmarshal(b, &allowed); err != nil {
		t.Fatalf("changes.yaml: %v", err)
	}
	for _, a := range allowed {
		if a.Reason == "" || !slices.Contains([]string{"modified", "added", "removed"}, a.Change) {
			t.Fatalf("changes.yaml: %s needs a reason and a change of modified, added or removed", a.Path)
		}
	}
	used := make([]bool, len(allowed))
	digests, err := filepath.Glob(filepath.Join(root, "v1.0.0", "*.digests"))
	if err != nil || len(digests) == 0 {
		t.Fatalf("no v1.0.0 digests: %v", err)
	}
	for _, d := range digests {
		name := strings.TrimSuffix(filepath.Base(d), ".digests")
		t.Run(name, func(t *testing.T) {
			want, err := readDigests(d)
			if err != nil {
				t.Fatal(err)
			}
			cfgBytes, err := os.ReadFile(filepath.Join(root, "configs", name+".yaml"))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := ParseConfig(cfgBytes)
			if err != nil {
				t.Fatal(err)
			}
			files, err := Render(cfg)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, f := range files {
				got[f.Path] = digest(f)
			}
			for _, diff := range diffDigests(want, got) {
				i := slices.IndexFunc(allowed, func(a allowedChange) bool {
					return a.Path == diff[0] && a.Change == diff[1] && (len(a.Configs) == 0 || slices.Contains(a.Configs, name))
				})
				if i < 0 {
					t.Errorf("%s is %s since v1.0.0 and changes.yaml does not allow it", diff[0], diff[1])
					continue
				}
				used[i] = true
			}
		})
	}
	for i, a := range allowed {
		if !used[i] {
			t.Errorf("changes.yaml allows %s (%s) but no configuration's render shows it: remove the entry", a.Path, a.Change)
		}
	}
}

// readDigests reads "<sha256>  <owner>  <path>" lines into path -> sha256.
func readDigests(p string) (map[string]string, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	s := bufio.NewScanner(bytes.NewReader(b))
	for s.Scan() {
		fields := strings.SplitN(s.Text(), "  ", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("%s: malformed line %q", p, s.Text())
		}
		out[fields[2]] = fields[0]
	}
	return out, s.Err()
}

// diffDigests lists [path, modified|added|removed] between the v1.0.0 and the current render, sorted by path.
func diffDigests(want, got map[string]string) [][2]string {
	var out [][2]string
	for p, w := range want {
		switch g, ok := got[p]; {
		case !ok:
			out = append(out, [2]string{p, "removed"})
		case g != w:
			out = append(out, [2]string{p, "modified"})
		}
	}
	for p := range got {
		if _, ok := want[p]; !ok {
			out = append(out, [2]string{p, "added"})
		}
	}
	slices.SortFunc(out, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	return out
}
