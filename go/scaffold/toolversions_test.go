package scaffold

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// toolPin is a tool the kit pins: how codegen/Dockerfile names its version, and how any other file names one.
type toolPin struct {
	tool      string
	source    *regexp.Regexp
	elsewhere []*regexp.Regexp
}

const versionNumber = `([0-9]+(?:\.[0-9]+)*)`

var toolPins = []toolPin{
	{"Go", regexp.MustCompile(`(?m)^FROM golang:` + versionNumber + `-`), []*regexp.Regexp{
		regexp.MustCompile(`\bgolang:` + versionNumber),
		regexp.MustCompile(`\bgo-version:\s*['"]?([^'"\s]+)`),
	}},
	{"Node", regexp.MustCompile(`(?m)^FROM node:` + versionNumber + `-`), []*regexp.Regexp{
		regexp.MustCompile(`\bnode:` + versionNumber),
		regexp.MustCompile(`\bnode-version:\s*['"]?([^'"\s]+)`),
	}},
	{"buf", regexp.MustCompile(`bufbuild/buf/cmd/buf@v` + versionNumber), []*regexp.Regexp{
		regexp.MustCompile(`bufbuild/buf/cmd/buf@v?([^'"\s]+)`),
	}},
	{"protoc-gen-go", regexp.MustCompile(`protobuf/cmd/protoc-gen-go@v` + versionNumber), []*regexp.Regexp{
		regexp.MustCompile(`protobuf/cmd/protoc-gen-go@v?([^'"\s]+)`),
	}},
	{"protoc-gen-connect-go", regexp.MustCompile(`connect/cmd/protoc-gen-connect-go@v` + versionNumber), []*regexp.Regexp{
		regexp.MustCompile(`connect/cmd/protoc-gen-connect-go@v?([^'"\s]+)`),
	}},
}

var (
	goVersionFile = regexp.MustCompile(`(?m)^\s*go-version-file: (?:go/)?go\.mod$`)
	nodeVersion   = regexp.MustCompile(`(?m)^\s*node-version: \S+$`)
	goDirective   = regexp.MustCompile(`(?m)^go (\S+)$`)
)

// The codegen image is where the kit pins Go, Node, buf and the two Go protoc plugins: every workflow, template, Dockerfile and constant that
// names a version of one names the image's, and a workflow sets up Go from go.mod and Node by that version.
func TestToolVersionsFollowTheCodegenImage(t *testing.T) {
	repo := filepath.Join(kitPath, "..")
	const source = "codegen/Dockerfile"
	pins := map[string]string{}
	for _, p := range toolPins {
		m := p.source.FindAllStringSubmatch(read(t, repo, source), -1)
		if len(m) != 1 {
			t.Fatalf("%s pins %s %d times, want once", source, p.tool, len(m))
		}
		pins[p.tool] = m[0][1]
	}
	followers := map[string]int{}
	for _, root := range []string{".github", "codegen", "go", "scripts"} {
		err := filepath.WalkDir(filepath.Join(repo, root), func(p string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() {
				if e.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			rel := filepath.ToSlash(strings.TrimPrefix(p, repo+string(filepath.Separator)))
			// A script's self-test feeds made-up images and logs to a fake docker, and this file holds the patterns:
			// neither selects a tool.
			if strings.HasSuffix(rel, "-test.sh") || rel == "go/scaffold/toolversions_test.go" {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			text := string(b)
			for _, pin := range toolPins {
				for _, re := range pin.elsewhere {
					for _, m := range re.FindAllStringSubmatch(text, -1) {
						if rel != source {
							followers[pin.tool]++
						}
						if m[1] != pins[pin.tool] {
							t.Errorf("%s: %q is not %s %s, which %s pins", rel, m[0], pin.tool, pins[pin.tool], source)
						}
					}
				}
			}
			if filepath.Base(filepath.Dir(p)) != "workflows" {
				return nil
			}
			if uses, named := strings.Count(text, "actions/setup-go@"), len(goVersionFile.FindAllString(text, -1)); uses != named {
				t.Errorf("%s sets up Go %d times and takes its version from go.mod %d times", rel, uses, named)
			}
			if uses, named := strings.Count(text, "actions/setup-node@"), len(nodeVersion.FindAllString(text, -1)); uses != named {
				t.Errorf("%s sets up Node %d times and names its version %d times", rel, uses, named)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range toolPins {
		if followers[p.tool] == 0 {
			t.Errorf("no file but %s names a version of %s: the search no longer finds them", source, p.tool)
		}
	}
	if m := goDirective.FindStringSubmatch(read(t, kitPath, "go.mod")); m == nil || m[1] != pins["Go"] {
		t.Errorf("go.mod's go directive %v is not Go %s, which %s pins", m, pins["Go"], source)
	}
	if goVersion != pins["Go"] {
		t.Errorf("goVersion %s is not Go %s, which %s pins", goVersion, pins["Go"], source)
	}
}
