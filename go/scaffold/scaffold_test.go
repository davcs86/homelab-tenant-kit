package scaffold

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The scaffold tests generate real repositories: they need buf, protoc-gen-go, protoc-gen-connect-go
// and protoc-gen-es on PATH (see README), and build protoc-gen-tenantkit themselves.
var kitPath string

func TestMain(m *testing.M) {
	code, err := setup(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(code)
}

func setup(m *testing.M) (int, error) {
	var err error
	if kitPath, err = filepath.Abs(".."); err != nil {
		return 0, err
	}
	bin, err := os.MkdirTemp("", "tenantkit-test-bin-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(bin)
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "protoc-gen-tenantkit"), "./cmd/protoc-gen-tenantkit")
	build.Dir = kitPath
	if out, err := build.CombinedOutput(); err != nil {
		return 0, fmt.Errorf("build protoc-gen-tenantkit: %v\n%s", err, out)
	}
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	os.Setenv(CodegenEnv, "local")
	for _, tool := range []string{"buf", "protoc-gen-go", "protoc-gen-connect-go", "protoc-gen-es"} {
		if _, err := exec.LookPath(tool); err != nil {
			return 0, fmt.Errorf("the scaffold tests need %s on PATH", tool)
		}
	}
	RegisterPart(versionedPart, Part{Files: func(cfg Config) ([]File, error) {
		if cfg.Kit == "v0.0.0" {
			return nil, nil
		}
		return []File{{Path: "versioned/new.yaml", Owner: Kit, Data: []byte("since: " + cfg.Kit + "\n")}}, nil
	}})
	for _, p := range testParts[:2] {
		RegisterPart(p, testPart(p))
	}
	return m.Run(), nil
}

// testParts are registered by the tests only, to exercise add and upgrade. versionedPart writes a kit
// file only from kit v0.0.1 on, as a new kit version that brings a new kit-owned path.
var testParts = []string{"testpart", "otherpart", versionedPart}

const versionedPart = "versionedpart"

func testPart(name string) Part {
	return Part{
		Files: func(cfg Config) ([]File, error) {
			return []File{
				{Path: name + "/wiring.yaml", Owner: Kit, Data: []byte("tenant: " + cfg.Name + "\n")},
				{Path: name + "/notes.yaml", Owner: Tenant, Data: []byte("notes: []\n")},
			}, nil
		},
		Manifest: func(Config) ([]byte, error) { return []byte(testPartManifest(name)), nil },
	}
}

func testPartManifest(name string) string {
	return "settings:\n  " + name + "_on: {type: boolean}\n"
}

const baseConfig = `kit: v0.0.0
name: reports
repository: github.com/example/reports
image: {registry: ghcr.io/example}
parts: [api]
store: sqlite
identity: [local]
acl: {resource_grants: false}
service_auth: token
exposure: private
`

func newRepo(t *testing.T, config string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "repo")
	if err := New(context.Background(), dir, []byte(config), NewOptions{KitPath: kitPath}); err != nil {
		t.Fatal(err)
	}
	return dir
}

// coveringSet returns the files of testdata/configs, the configurations kit CI generates.
func coveringSet(t *testing.T) map[string][]byte {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(kitPath, "..", "testdata", "configs", "*.yaml"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no covering set: %v", err)
	}
	out := map[string][]byte{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(p)] = b
	}
	return out
}

var (
	generatedOnce sync.Once
	generated     map[string]string
	generatedErr  error
)

// generatedRepos generates each covering configuration once for the tests that only read the result.
func generatedRepos(t *testing.T) map[string]string {
	t.Helper()
	configs := coveringSet(t)
	generatedOnce.Do(func() {
		root, err := os.MkdirTemp("", "tenantkit-covering-")
		if err != nil {
			generatedErr = err
			return
		}
		generated = map[string]string{}
		for name, cfg := range configs {
			dir := filepath.Join(root, strings.TrimSuffix(name, ".yaml"))
			if err := New(context.Background(), dir, cfg, NewOptions{KitPath: kitPath}); err != nil {
				generatedErr = fmt.Errorf("%s: %w", name, err)
				return
			}
			generated[name] = dir
		}
	})
	if generatedErr != nil {
		t.Fatal(generatedErr)
	}
	return generated
}

type entry struct {
	mode fs.FileMode
	data string
}

func snapshot(t *testing.T, dir string) map[string]entry {
	t.Helper()
	out := map[string]entry{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			out[rel] = entry{mode: fs.ModeSymlink, data: target}
			return err
		}
		b, err := os.ReadFile(p)
		out[rel] = entry{mode: info.Mode().Perm(), data: string(b)}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func diffTrees(a, b map[string]entry) []string {
	var diffs []string
	for p, ea := range a {
		if eb, ok := b[p]; !ok {
			diffs = append(diffs, "only in first: "+p)
		} else if ea != eb {
			diffs = append(diffs, "differs: "+p)
		}
	}
	for p := range b {
		if _, ok := a[p]; !ok {
			diffs = append(diffs, "only in second: "+p)
		}
	}
	slices.Sort(diffs)
	return diffs
}

func run(t *testing.T, dir string, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

func TestNewIsDeterministic(t *testing.T) {
	a, b := newRepo(t, baseConfig), newRepo(t, baseConfig)
	if d := diffTrees(snapshot(t, a), snapshot(t, b)); len(d) > 0 {
		t.Fatalf("two runs differ:\n%s", strings.Join(d, "\n"))
	}
}

// TENANTKIT_TEST_BUILD_CONFIG names the one covering configuration to build and test here; unset, it is all of them.
// CI sets it: its generate legs run these steps and more on every configuration.
func TestGeneratedRepoBuildsAndTests(t *testing.T) {
	repos := generatedRepos(t)
	if only := os.Getenv("TENANTKIT_TEST_BUILD_CONFIG"); only != "" {
		dir, ok := repos[only]
		if !ok {
			t.Fatalf("TENANTKIT_TEST_BUILD_CONFIG=%s is not in testdata/configs", only)
		}
		repos = map[string]string{only: dir}
	}
	for name, dir := range repos {
		t.Run(name, func(t *testing.T) {
			if out := run(t, dir, "gofmt", "-l", "."); strings.TrimSpace(out) != "" {
				t.Fatalf("gofmt: unformatted files:\n%s", out)
			}
			run(t, dir, "go", "vet", "./...")
			run(t, dir, "go", "build", "./...")
			run(t, dir, "go", "test", "-count=1", "./...")
			run(t, dir, "go", "tool", "tenantkit", "check")
			run(t, dir, "bash", "scripts/platform-manifest-test.sh")
		})
	}
}

var (
	emailLiteral = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	adminAsUser  = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\b(user|username|login)\b["']?\s*[:=,]\s*["']admin["']`),
		regexp.MustCompile(`(?i)admin\s+create\s+["']?admin\b`),
		regexp.MustCompile(`(?i)ADMIN_(USERNAME|USER|LOGIN|PASSWORD)`),
	}
	passwordLiteral = regexp.MustCompile(`(?i)password\s*[:=]\s*["'][^"'\s]+["']`)
)

// thirdParty is code generated from another module's contracts (protovalidate's, for the UI); its comments are not ours.
func thirdParty(p string) bool {
	return strings.HasPrefix(filepath.ToSlash(p), "ui/src/lib/gen/buf/")
}

func TestNoIdentityLiteral(t *testing.T) {
	for name, dir := range generatedRepos(t) {
		for p, e := range snapshot(t, dir) {
			if strings.HasSuffix(p, "_test.go") || p == "go.sum" || e.mode == fs.ModeSymlink || thirdParty(p) {
				continue
			}
			if m := emailLiteral.FindString(e.data); m != "" {
				t.Errorf("%s: %s: email literal %q", name, p, m)
			}
			for _, re := range adminAsUser {
				if m := re.FindString(e.data); m != "" {
					t.Errorf("%s: %s: admin as a username: %q", name, p, m)
				}
			}
			if m := passwordLiteral.FindString(e.data); m != "" {
				t.Errorf("%s: %s: password literal %q", name, p, m)
			}
		}
	}
}

func TestCheckDetectsEditedKitFile(t *testing.T) {
	dir := newRepo(t, baseConfig)
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("fresh repo: problems %v, err %v", problems, err)
	}
	tenantFile := filepath.Join(dir, "api", "internal", "service", "service.go")
	appendTo(t, tenantFile, "\n// A tenant edit.\n")
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after a tenant edit: problems %v, err %v", problems, err)
	}
	kitFile := filepath.Join("api", "cmd", "reports-api", "main.go")
	appendTo(t, filepath.Join(dir, kitFile), "\n// An edit.\n")
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, kitFile) }) {
		t.Fatalf("problems %v do not name %s", problems, kitFile)
	}
}

func TestCheckDetectsKitVersionMismatch(t *testing.T) {
	dir := newRepo(t, baseConfig)
	cfgPath := filepath.Join(dir, ConfigFile)
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, bytes.Replace(b, []byte("kit: v0.0.0"), []byte("kit: v0.0.9"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, "go.mod") }) {
		t.Fatalf("problems %v do not name go.mod", problems)
	}
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func tenantFiles(t *testing.T, dir string) map[string]entry {
	t.Helper()
	cfg, err := readConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	all := snapshot(t, dir)
	out := map[string]entry{}
	for _, f := range files {
		if f.Owner == Tenant {
			out[f.Path] = all[filepath.FromSlash(f.Path)]
		}
	}
	for _, p := range []string{ConfigFile, "go.mod"} {
		out[p] = all[p]
	}
	return out
}

func TestAddNeverTouchesTenantFiles(t *testing.T) {
	dir := newRepo(t, baseConfig)
	appendTo(t, filepath.Join(dir, "api", "internal", "service", "service.go"), "\n// A tenant edit.\n")
	appendTo(t, filepath.Join(dir, "api", "acl", "roles.yaml"), "# A tenant edit.\n")
	before := tenantFiles(t, dir)

	var out bytes.Buffer
	if err := Add(context.Background(), dir, "testpart", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), testPartManifest("testpart")) {
		t.Fatalf("add did not print the manifest snippet; printed:\n%s", out.String())
	}
	after := snapshot(t, dir)
	for p, e := range before {
		if p == ConfigFile {
			continue
		}
		if after[filepath.FromSlash(p)] != e {
			t.Errorf("add changed tenant-owned %s", p)
		}
	}
	cfg, err := readConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cfg.Parts, "testpart") {
		t.Fatalf("parts %v lack testpart", cfg.Parts)
	}
	for _, p := range []string{"testpart/wiring.yaml", "testpart/notes.yaml"} {
		if _, ok := after[filepath.FromSlash(p)]; !ok {
			t.Errorf("add did not write %s", p)
		}
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, "settings.testpart_on") }) {
		t.Fatalf("before the snippet is merged, problems %v do not name settings.testpart_on", problems)
	}
	appendTo(t, filepath.Join(dir, ManifestFile), testPartManifest("testpart"))
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after add and merge: problems %v, err %v", problems, err)
	}

	appendTo(t, filepath.Join(dir, "testpart", "notes.yaml"), "# A tenant edit.\n")
	kitFile := filepath.Join("api", "Dockerfile")
	appendTo(t, filepath.Join(dir, kitFile), "# An edit.\n")
	before = snapshot(t, dir)
	err = Add(context.Background(), dir, "otherpart", io.Discard)
	if err == nil || !strings.Contains(err.Error(), kitFile) {
		t.Fatalf("add over an edited kit file: err %v, want one naming %s", err, kitFile)
	}
	if d := diffTrees(before, snapshot(t, dir)); len(d) > 0 {
		t.Fatalf("a refused add changed files:\n%s", strings.Join(d, "\n"))
	}
}

func TestAddRefusesUnavailablePart(t *testing.T) {
	dir := newRepo(t, baseConfig)
	before := snapshot(t, dir)
	for _, part := range []string{"web"} {
		err := Add(context.Background(), dir, part, io.Discard)
		if err == nil || !strings.Contains(err.Error(), `unknown part "web"`) {
			t.Errorf("add %s: err %v", part, err)
		}
	}
	if d := diffTrees(before, snapshot(t, dir)); len(d) > 0 {
		t.Fatalf("a refused add changed files:\n%s", strings.Join(d, "\n"))
	}
}

func TestUpgradeRewritesOnlyKitFiles(t *testing.T) {
	dir := newRepo(t, baseConfig)
	appendTo(t, filepath.Join(dir, "api", "internal", "service", "service.go"), "\n// A tenant edit.\n")
	before := tenantFiles(t, dir)
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, dir)
	for p, e := range before {
		if p == ConfigFile || p == "go.mod" {
			continue
		}
		if after[filepath.FromSlash(p)] != e {
			t.Errorf("upgrade changed tenant-owned %s", p)
		}
	}
	cfg, err := readConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Kit != "v0.0.1" {
		t.Fatalf("kit is %s after upgrade", cfg.Kit)
	}
	if !strings.Contains(after["go.mod"].data, KitModule+" v0.0.1") {
		t.Fatalf("go.mod does not require the new kit version:\n%s", after["go.mod"].data)
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}

	kitFile := filepath.Join("scripts", "smoke.sh")
	appendTo(t, filepath.Join(dir, kitFile), "# An edit.\n")
	before2 := snapshot(t, dir)
	err = Upgrade(context.Background(), dir, "v0.0.2")
	if err == nil || !strings.Contains(err.Error(), kitFile) {
		t.Fatalf("upgrade over an edited kit file: err %v, want one naming %s", err, kitFile)
	}
	if d := diffTrees(before2, snapshot(t, dir)); len(d) > 0 {
		t.Fatalf("a refused upgrade changed files:\n%s", strings.Join(d, "\n"))
	}
}

func TestUpgradeKeepsTenantManifestEdit(t *testing.T) {
	dir := newRepo(t, baseConfig)
	appendTo(t, filepath.Join(dir, ManifestFile), "settings:\n  extra: {type: boolean, default: false}\n")
	before := snapshot(t, dir)[ManifestFile]
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(t, dir)[ManifestFile]; after != before {
		t.Fatalf("upgrade rewrote %s:\n%s", ManifestFile, after.data)
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}
	if err := CheckManifest(dir); err != nil {
		t.Fatal(err)
	}
}

func TestCheckNamesMissingManifestEntry(t *testing.T) {
	dir := newRepo(t, baseConfig)
	path := filepath.Join(dir, ManifestFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["services"] = map[string]any{"other": map[string]any{"image": "api", "mem_limit": "96m"}}
	if b, err = yaml.Marshal(m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, "services.api") }) {
		t.Fatalf("problems %v do not name services.api", problems)
	}
	if err := CheckManifest(dir); err == nil || !strings.Contains(err.Error(), "services.api") {
		t.Fatalf("check --manifest: err %v, want one naming services.api", err)
	}
}

var ownerRef = regexp.MustCompile(`\b(?:ghcr\.io|github\.com)/([A-Za-z0-9_.-]+)`)

// TestNoOwnerLiteral: the kit's owner appears only in the kit's module path and its codegen image,
// and every other owner in a generated tree is one tenantkit.yaml supplied.
func TestNoOwnerLiteral(t *testing.T) {
	kitOwner := strings.Split(KitModule, "/")[1]
	err := fs.WalkDir(templates, "templates", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := templates.ReadFile(p)
		if strings.Contains(string(b), kitOwner) {
			t.Errorf("template %s names %s", p, kitOwner)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	importLine := regexp.MustCompile(`^\s*(?:import\s+)?(?:\w+\s+)?"` + regexp.QuoteMeta(KitModule) + `(?:/[\w./-]+)?"$`)
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	cmd, err := filepath.Glob(filepath.Join("..", "cmd", "tenantkit", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range append(sources, cmd...) {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(b), "\n") {
			if !strings.Contains(line, kitOwner) || importLine.MatchString(line) ||
				line == `const codegenRepository = "`+codegenRepository+`"` {
				continue
			}
			t.Errorf("%s:%d names %s: %s", p, i+1, kitOwner, line)
		}
	}
	configs := coveringSet(t)
	for name, dir := range generatedRepos(t) {
		cfg, err := ParseConfig(configs[name])
		if err != nil {
			t.Fatal(err)
		}
		allowed := []string{}
		for _, ref := range []string{cfg.Image.Registry, cfg.Repository, cfg.ModulePath()} {
			if m := ownerRef.FindStringSubmatch(ref); m != nil {
				allowed = append(allowed, m[1])
			}
		}
		for p, e := range snapshot(t, dir) {
			if p == "go.mod" || p == "go.sum" || e.mode == fs.ModeSymlink {
				continue
			}
			// Only go.mod may point at the kit checkout (--kit-path); the UI installs published packages.
			if strings.Contains(e.data, kitPath) {
				t.Errorf("%s: %s names the kit checkout %s", name, p, kitPath)
			}
			if thirdParty(p) {
				continue
			}
			text := strings.ReplaceAll(strings.ReplaceAll(e.data, KitModule, ""), codegenRepository, "")
			if strings.Contains(text, kitOwner) {
				t.Errorf("%s: %s names %s", name, p, kitOwner)
			}
			for _, m := range ownerRef.FindAllStringSubmatch(text, -1) {
				if !slices.Contains(allowed, m[1]) {
					t.Errorf("%s: %s names owner %q, tenantkit.yaml supplied %v", name, p, m[1], allowed)
				}
			}
		}
	}
}

func TestAddRefusesTenantFileAtNewKitPath(t *testing.T) {
	dir := newRepo(t, baseConfig)
	if err := os.MkdirAll(filepath.Join(dir, "testpart"), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join("testpart", "wiring.yaml")
	if err := os.WriteFile(filepath.Join(dir, mine), []byte("mine: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	err := Add(context.Background(), dir, "testpart", io.Discard)
	if err == nil || !strings.Contains(err.Error(), mine) {
		t.Fatalf("err %v, want one naming %s", err, mine)
	}
	if d := diffTrees(before, snapshot(t, dir)); len(d) > 0 {
		t.Fatalf("a refused add changed files:\n%s", strings.Join(d, "\n"))
	}
}

func TestUpgradeRefusesTenantFileAtNewKitPath(t *testing.T) {
	dir := newRepo(t, strings.Replace(baseConfig, "parts: [api]", "parts: [api, "+versionedPart+"]", 1))
	if err := os.MkdirAll(filepath.Join(dir, "versioned"), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join("versioned", "new.yaml")
	if err := os.WriteFile(filepath.Join(dir, mine), []byte("mine: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	err := Upgrade(context.Background(), dir, "v0.0.1")
	if err == nil || !strings.Contains(err.Error(), mine) {
		t.Fatalf("err %v, want one naming %s", err, mine)
	}
	if d := diffTrees(before, snapshot(t, dir)); len(d) > 0 {
		t.Fatalf("a refused upgrade changed files:\n%s", strings.Join(d, "\n"))
	}
}

func TestAddPrintsOnlyItsOwnMissingEntries(t *testing.T) {
	dir := newRepo(t, baseConfig)
	manifest := filepath.Join(dir, ManifestFile)
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	// The API part now lacks its backup entry; testpart's entries are already present.
	b, _, _ = bytes.Cut(b, []byte("backup:"))
	b = append(b, testPartManifest("testpart")...)
	if err := os.WriteFile(manifest, b, 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := Add(context.Background(), dir, "testpart", &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() > 0 {
		t.Fatalf("add printed although testpart's entries are present:\n%s", out.String())
	}
}

func TestNewRefusesExistingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "api"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "api", "Dockerfile"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := New(context.Background(), dir, []byte(baseConfig), NewOptions{KitPath: kitPath})
	if err == nil || !strings.Contains(err.Error(), filepath.Join("api", "Dockerfile")) {
		t.Fatalf("err %v, want one naming api/Dockerfile", err)
	}
}

func TestRefusesUnknownChoice(t *testing.T) {
	cases := []struct{ from, to, want string }{
		{"parts: [api]", "parts: [api, web]", `unknown part "web"`},
		{"parts: [api]", "parts: []", "parts must contain api"},
		{"store: sqlite", "store: mysql", `unknown store "mysql"`},
		{"identity: [local]", "identity: [local, kerberos]", `unknown identity source "kerberos"`},
		{"identity: [local]", "identity: [ldap, ldap]", `identity source "ldap" is listed twice`},
		{"identity: [local]", "identity: []", "identity must name at least one source"},
		{"service_auth: token", "service_auth: mtls", "service_auth mtls needs the home-VM manifest kind"},
		{"service_auth: token", "service_auth: magic", `unknown service_auth "magic"`},
		{"exposure: private", "exposure: internet", `unknown exposure "internet"`},
		{"exposure: private\n", "exposure: private\nexternal_accounts: everyone\n", `unknown external_accounts "everyone"`},
		{"name: reports", "name: Reports", `name "Reports"`},
		{"kit: v0.0.0", "kit: latest", `kit "latest"`},
		{"image: {registry: ghcr.io/example}", "image: {registry: ghcr.io/example:1.0}", `image.registry "ghcr.io/example:1.0"`},
		{"image: {registry: ghcr.io/example}", "image: {registry: ghcr.io/example@sha256:00}", `image.registry "ghcr.io/example@sha256:00"`},
		{"image: {registry: ghcr.io/example}\n", "", "image.registry is required"},
		{"image: {registry: ghcr.io/example}", "image: {registry: ghcr.io/example, repositories: {web: ghcr.io/example/web}}", `unknown image.repositories key "web"`},
		{"image: {registry: ghcr.io/example}", "image: {registry: ghcr.io/example, repositories: {ui: ghcr.io/example/web}}", "image.repositories.ui is set but parts has no ui"},
		{"image: {registry: ghcr.io/example}", "image: {registry: ghcr.io/example, repositories: {api: ghcr.io/example/api:1.0}}", `image.repositories.api "ghcr.io/example/api:1.0"`},
		{"image: {registry: ghcr.io/example}", "image: {registry: ghcr.io/example, repositories: {api: ghcr.io/example/api@sha256:00}}", `image.repositories.api "ghcr.io/example/api@sha256:00"`},
		{"repository: github.com/example/reports\n", "", "repository is required"},
		{"repository: github.com/example/reports", "repository: https://github.com/example/reports", `repository "https://github.com/example/reports"`},
		{"repository: github.com/example/reports", "repository: github.com/example/reports\nmodule: \"bad path\"", `module "bad path"`},
		{"exposure: private\n", "exposure: private\ncolour: blue\n", "colour"},
		{"store: sqlite", "store: postgres\nbackup: false", "backup: false needs store sqlite"},
	}
	for _, c := range cases {
		cfg := strings.Replace(baseConfig, c.from, c.to, 1)
		if cfg == baseConfig {
			t.Fatalf("case %q changes nothing", c.to)
		}
		_, err := ParseConfig([]byte(cfg))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want one containing %s", c.to, err, c.want)
		}
	}
	if _, err := ParseConfig([]byte(baseConfig)); err != nil {
		t.Fatalf("base config: %v", err)
	}
}

func TestCoveringSetCoversEveryAvailableChoice(t *testing.T) {
	seen := map[string]bool{}
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, p := range cfg.Parts {
			seen["parts="+p] = true
		}
		for _, s := range cfg.Identity {
			seen["identity="+s] = true
		}
		seen["store="+cfg.Store] = true
		seen[fmt.Sprintf("resource_grants=%t", cfg.ACL.ResourceGrants)] = true
		seen["external_accounts="+cfg.ExternalAccounts] = true
	}
	want := []string{"resource_grants=false", "resource_grants=true", "external_accounts=", "external_accounts=existing"}
	for _, p := range AvailableParts() {
		if !slices.Contains(testParts, p) {
			want = append(want, "parts="+p)
		}
	}
	for _, s := range AvailableStores {
		want = append(want, "store="+s)
	}
	for _, s := range AvailableIdentitySources {
		want = append(want, "identity="+s)
	}
	for _, w := range want {
		if !seen[w] {
			t.Errorf("no configuration in testdata/configs has %s", w)
		}
	}
}

func TestGeneratedManifestPassesThePlatformSchema(t *testing.T) {
	for name, dir := range generatedRepos(t) {
		b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateManifest(b); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := "schema: 1\nname: reports\nimages: {}\nservices: {}\n"
	if err := ValidateManifest([]byte(bad)); err == nil {
		t.Fatal("a manifest without images or services passed")
	}
}

// TestVendoredCopiesMatchKit keeps the templates' copies of kit files equal to their sources.
func TestVendoredCopiesMatchKit(t *testing.T) {
	repo := filepath.Join(kitPath, "..")
	cfg, err := ParseConfig([]byte(baseConfig))
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"proto/tenantkit/auth/v1/options.proto", "buf.lock"} {
		want, err := os.ReadFile(filepath.Join(repo, src))
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(files, func(f File) bool { return f.Path == src })
		if i < 0 {
			t.Fatalf("%s is not generated", src)
		}
		_, got, _ := bytes.Cut(files[i].Data, []byte("\n"))
		if !bytes.Equal(got, want) {
			t.Errorf("the generated %s, after its header, differs from the kit's", src)
		}
	}
	// The design system's documents (ui/design-system/*.md), vendored into .agents/design-system/ (OQ-13).
	docs, err := filepath.Glob(filepath.Join(repo, "ui", "design-system", "*.md"))
	if err != nil || len(docs) == 0 {
		t.Fatalf("no ui/design-system/*.md: %v", err)
	}
	vendoredDocs := map[string]bool{}
	for _, doc := range docs {
		p := ".agents/design-system/" + filepath.Base(doc)
		vendoredDocs[p] = true
		want, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(files, func(f File) bool { return f.Path == p })
		if i < 0 {
			t.Errorf("%s is not generated", p)
			continue
		}
		header, got, _ := bytes.Cut(files[i].Data, []byte("\n"))
		if string(header) != "<!-- "+Header+" -->" || files[i].Owner != Kit {
			t.Errorf("%s is not a kit-owned file with the header", p)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("the generated %s, after its header, differs from ui/design-system/%s", p, filepath.Base(doc))
		}
	}
	for _, f := range files {
		if strings.HasPrefix(f.Path, ".agents/design-system/") && !vendoredDocs[f.Path] {
			t.Errorf("%s is generated but is not a document of ui/design-system/", f.Path)
		}
	}
	codegen, err := os.ReadFile(filepath.Join(repo, "codegen", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	dockerfile, err := os.ReadFile("templates/api/kit/api/Dockerfile.tmpl")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(codegen), "\n") {
		// The API builds with the codegen image's Go toolchain; their runtime stages differ.
		if strings.HasPrefix(line, "FROM golang:") {
			image := strings.Fields(line)[1]
			if !bytes.Contains(dockerfile, []byte(image)) {
				t.Errorf("api/Dockerfile does not use the kit's pinned %s", image)
			}
		}
	}
	gomod, err := os.ReadFile(filepath.Join(kitPath, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(gomod, []byte("\ngo "+goVersion+"\n")) {
		t.Errorf("goVersion %s is not the kit's go directive", goVersion)
	}
}

func TestReadConfigFindsNothingOutsideARepo(t *testing.T) {
	_, err := FindRoot(t.TempDir())
	if !errors.Is(err, ErrNoConfig) {
		t.Fatalf("err %v, want ErrNoConfig", err)
	}
}

func TestReferencesFollowConfig(t *testing.T) {
	cfg, err := ParseConfig([]byte(baseConfig))
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"api/Dockerfile":                 `org.opencontainers.image.source="https://github.com/example/reports"`,
		ManifestFile:                     "repository: ghcr.io/example/reports-api",
		".github/workflows/ci.yml":       `ref="ghcr.io/example/reports-api:${GITHUB_SHA}"`,
		"proto/reports/v1/reports.proto": `option go_package = "github.com/example/reports/gen/reports/v1;reportsv1";`,
	}
	for _, f := range files {
		if w, ok := want[f.Path]; ok {
			if !strings.Contains(string(f.Data), w) {
				t.Errorf("%s lacks %s", f.Path, w)
			}
			delete(want, f.Path)
		}
	}
	if len(want) > 0 {
		t.Errorf("not generated: %v", want)
	}
	for cfgText, module := range map[string]string{
		baseConfig: "github.com/example/reports",
		strings.Replace(baseConfig, "parts:", "module: example.test/reports\nparts:", 1): "example.test/reports",
	} {
		c, err := ParseConfig([]byte(cfgText))
		if err != nil {
			t.Fatal(err)
		}
		b, err := goMod(c, "")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "replace") {
			t.Errorf("go.mod without a kit path has a replace directive:\n%s", b)
		}
		if !strings.HasPrefix(string(b), "module "+module+"\n") {
			t.Errorf("go.mod starts %q, want module %s", strings.SplitN(string(b), "\n", 2)[0], module)
		}
	}
}

// legacyRoles is a roles.yaml written before the kit had user-administration permissions.
const legacyRoles = "roles:\n  admin: [item:read, item:write]\n"

// A tenant whose roles.yaml predates user administration upgrades cleanly and is told what to add.
func TestUpgradeOfAnOlderRoleSetPrintsANotice(t *testing.T) {
	dir := newRepo(t, baseConfig)
	if n := Notices(dir); len(n) != 0 {
		t.Fatalf("notices for the generated role set: %v", n)
	}
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(RolesFile)), []byte(legacyRoles), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}
	for _, cmd := range [][]string{{"tool", "tenantkit", "upgrade"}, {"tool", "tenantkit", "check"}} {
		out := run(t, dir, "go", cmd...)
		for _, want := range []string{"notice: " + RolesFile, "tenantkit_users:read, tenantkit_users:manage]"} {
			if !strings.Contains(out, want) {
				t.Errorf("go %s printed no %q:\n%s", strings.Join(cmd, " "), want, out)
			}
		}
	}
}

// A list with the sheet code of an older add-screen skill is told what the package does in its place.
func TestNoticeOfACopiedSheet(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-ui-local-sso.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := newRepo(t, string(b))
	if n := Notices(dir); len(n) != 0 {
		t.Fatalf("notices of a new tenant: %v", n)
	}
	copied := filepath.Join(dir, "ui", "src", "routes", "(app)", "items", "sheet.ts")
	if err := os.MkdirAll(filepath.Dir(copied), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, []byte("const result = await preloadData(href);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := Notices(dir)
	if len(n) != 1 {
		t.Fatalf("notices %v, want one", n)
	}
	for _, want := range []string{"ui/src/routes/(app)/items/sheet.ts", "DrawerHost", ".agents/tenantkit.md"} {
		if !strings.Contains(n[0], want) {
			t.Errorf("the notice names no %q: %s", want, n[0])
		}
	}
}

// A submit function of the tenant that calls savedAs inside is told to put once around itself.
func TestNoticeOfSavedAsInside(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-ui-local-sso.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := newRepo(t, string(b))
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, "ui", "src", "lib", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("plain.svelte", "<form use:enhance={savedAs(`Renamed (${name})`)}>\n")
	write("guarded.ts", "const submit = once((input) => savedAs('Renamed')(input));\n")
	if n := Notices(dir); len(n) != 0 {
		t.Fatalf("notices %v, want none", n)
	}
	write("card.svelte.ts", "submit = (input) => { const failed = savedAs('')(input); };\n")
	write("rename.svelte", "const renamed = savedAs({ message: told(name), after: 'stay' })(input);\ntiles.once('load', go);\n")
	n := Notices(dir)
	if len(n) != 1 {
		t.Fatalf("notices %v, want one", n)
	}
	for _, want := range []string{"ui/src/lib/card.svelte.ts\n", "ui/src/lib/rename.svelte", "once(", ".agents/tenantkit.md"} {
		if !strings.Contains(n[0], want) {
			t.Errorf("the notice names no %q: %s", want, n[0])
		}
	}
}

// TestNoticeOfALoggedErrorText: a file of the tenant that logs an error's own text, as the kit's service template did,
// is named once; a new app, a test and a line that logs the class are not.
func TestNoticeOfALoggedErrorText(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-ui-local-sso.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := newRepo(t, string(b))
	write := func(name, line string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "api", "internal", "service", name), []byte("package service\n\n// "+line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("class.go", `log.Error("failed", slog.String("error", kitstore.ErrorClass(err)))`)
	write("text_test.go", `log.Error("failed", slog.String("error", err.Error()))`)
	if n := Notices(dir); len(n) != 0 {
		t.Fatalf("notices %v, want none", n)
	}
	write("reminders.go", `log.Error("failed", slog.String("error", err.Error()))`)
	write("worker.go", `log.Error("failed", slog.String("cause", res.err.Error()), slog.Int("n", n))`)
	n := Notices(dir)
	if len(n) != 1 {
		t.Fatalf("notices %v, want one", n)
	}
	for _, want := range []string{"api/internal/service/reminders.go\n", "api/internal/service/worker.go", "kitstore.ErrorClass(", ".agents/tenantkit.md"} {
		if !strings.Contains(n[0], want) {
			t.Errorf("the notice names no %q: %s", want, n[0])
		}
	}
}

// image.repositories replaces <registry>/<name>-<key> in every place the repository is written (spec 2026-12-09 G7).
func TestRepositoryOverrideReachesManifestAndCI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-ui-local-repos.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	api, ui := cfg.Image.Repositories["api"], cfg.Image.Repositories["ui"]
	if api == "" || ui == "" {
		t.Fatalf("api-ui-local-repos.yaml overrides api %q and ui %q, want both", api, ui)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Path] = string(f.Data)
	}
	for _, part := range []string{"api", "ui"} {
		snippet, err := parts[part].Manifest(cfg)
		if err != nil {
			t.Fatal(err)
		}
		got[part+" manifest snippet"] = string(snippet)
	}
	for where, wants := range map[string][]string{
		"api manifest snippet":     {"api: {repository: " + api + "}"},
		"ui manifest snippet":      {"ui: {repository: " + ui + "}"},
		"platform-tenant.yml":      {"api: {repository: " + api + "}", "ui: {repository: " + ui + "}"},
		".github/workflows/ci.yml": {`ref="` + api + `:${GITHUB_SHA}"`, `ref="` + ui + `:${GITHUB_SHA}"`},
	} {
		for _, want := range wants {
			if !strings.Contains(got[where], want) {
				t.Errorf("%s lacks %q", where, want)
			}
		}
		for _, derived := range []string{cfg.Image.Registry + "/" + cfg.Name + "-api", cfg.Image.Registry + "/" + cfg.Name + "-ui"} {
			if strings.Contains(got[where], derived) {
				t.Errorf("%s still names the derived repository %s", where, derived)
			}
		}
	}
}

const (
	pushStep      = "Push by commit, then move :main"
	pushCondition = "github.event_name == 'push' && github.ref == 'refs/heads/main'"
	ciSHA         = "0123456789abcdef0123456789abcdef01234567"
)

type ciWorkflow struct {
	On   map[string]any `yaml:"on"`
	Jobs map[string]struct {
		Steps []ciStep `yaml:"steps"`
	} `yaml:"jobs"`
}

type ciStep struct {
	Name string `yaml:"name"`
	If   string `yaml:"if"`
	Run  string `yaml:"run"`
}

// renderedCI parses the .github/workflows/ci.yml a configuration renders.
func renderedCI(t *testing.T, cfg Config) ciWorkflow {
	t.Helper()
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(files, func(f File) bool { return f.Path == ".github/workflows/ci.yml" })
	if i < 0 {
		t.Fatal(".github/workflows/ci.yml is not rendered")
	}
	var w ciWorkflow
	if err := yaml.Unmarshal(files[i].Data, &w); err != nil {
		t.Fatalf("ci.yml: %v", err)
	}
	return w
}

// runPushStep runs the image job's push step as Actions runs a run: script, with docker and gh stubbed: gh answers
// head as main's head, a push of failPush fails, and the registry reports mainDigest for :main. It returns the
// stubs' log of commands, the step's output and its error.
func runPushStep(t *testing.T, cfg Config, head, failPush, mainDigest string) (log, out string, err error) {
	t.Helper()
	w := renderedCI(t, cfg)
	steps := w.Jobs["image"].Steps
	i := slices.IndexFunc(steps, func(s ciStep) bool { return s.Name == pushStep })
	if i < 0 {
		t.Fatalf("the image job has no step %q", pushStep)
	}
	if steps[i].If != pushCondition {
		t.Fatalf("%q runs if %q, want %q", pushStep, steps[i].If, pushCondition)
	}
	dir := t.TempDir()
	stubs := map[string]string{
		"docker": `echo "docker $*" >> "$LOG"
case "$1 $2" in
login*) cat >/dev/null ;;
"push $FAIL_PUSH") exit 1 ;;
inspect*) echo "${4%:*}@sha256:1111" ;;
"buildx imagetools") case "$4" in *:main) echo "{\"digest\":\"$MAIN_DIGEST\"}" ;; *) echo '{"digest":"sha256:1111"}' ;; esac ;;
esac
`,
		"gh": `echo "gh $*" >> "$LOG"
echo "$HEAD_SHA"
`,
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := filepath.Join(dir, "step.sh")
	if err := os.WriteFile(script, []byte(steps[i].Run), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "log")
	cmd := exec.Command("bash", "--noprofile", "--norc", "-eo", "pipefail", script)
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG="+logPath,
		"GITHUB_SHA="+ciSHA, "GITHUB_TOKEN=token", "GITHUB_ACTOR=ci", "GITHUB_REPOSITORY=example/reports",
		"GITHUB_STEP_SUMMARY="+filepath.Join(dir, "summary"), "HEAD_SHA="+head, "FAIL_PUSH="+failPush,
		"MAIN_DIGEST="+mainDigest)
	b, err := cmd.CombinedOutput()
	l, _ := os.ReadFile(logPath)
	return string(l), string(b), err
}

// ciRepos are the repositories CI pushes for a configuration.
func ciRepos(cfg Config) []string {
	if slices.Contains(cfg.Parts, "ui") {
		return []string{cfg.ImageRepository("api"), cfg.ImageRepository("ui")}
	}
	return []string{cfg.ImageRepository("api")}
}

// On a push to main, CI pushes every image by commit, then checks the commit is still main's head, and only then
// moves each image's :main to the same local image and asserts the registry's :main digest (spec 2026-12-09 G8).
func TestCIMovesMainAfterEveryShaPush(t *testing.T) {
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatal(err)
		}
		repos := ciRepos(cfg)
		t.Run(name, func(t *testing.T) {
			log, out, err := runPushStep(t, cfg, ciSHA, "", "sha256:1111")
			if err != nil {
				t.Fatalf("push step: %v\n%s", err, out)
			}
			lines := strings.Split(log, "\n")
			at := func(prefix string) int {
				return slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, prefix) })
			}
			head := at("gh api repos/example/reports/git/ref/heads/main")
			if head < 0 {
				t.Fatalf("no head check:\n%s", log)
			}
			for _, r := range repos {
				sha, tag, main := at("docker push "+r+":"+ciSHA), at("docker tag "+r+":"+ciSHA+" "+r+":main"), at("docker push "+r+":main")
				if sha < 0 || sha > head || tag < head || main < tag {
					t.Errorf("%s: push :<sha> at %d, head check at %d, tag :main at %d, push :main at %d, want that order:\n%s", r, sha, head, tag, main, log)
				}
			}
		})
		t.Run(name+"/a failed sha push moves nothing", func(t *testing.T) {
			log, _, err := runPushStep(t, cfg, ciSHA, repos[len(repos)-1]+":"+ciSHA, "sha256:1111")
			if err == nil || strings.Contains(log, "gh ") || strings.Contains(log, ":main") {
				t.Errorf("err %v; log:\n%s", err, log)
			}
		})
		t.Run(name+"/a :main digest that differs fails", func(t *testing.T) {
			if _, out, err := runPushStep(t, cfg, ciSHA, "", "sha256:2222"); err == nil {
				t.Errorf("the step passed with :main at another digest:\n%s", out)
			}
		})
	}
}

// A commit that is no longer main's head (a re-run of an older one) pushes by commit but leaves :main, and passes.
func TestCIMainNotMovedWhenNoLongerHead(t *testing.T) {
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatal(err)
		}
		log, out, err := runPushStep(t, cfg, "fedcba9876543210fedcba9876543210fedcba98", "", "sha256:1111")
		if err != nil {
			t.Errorf("%s: the step failed: %v\n%s", name, err, out)
		}
		if strings.Contains(log, ":main") || !strings.Contains(out, ":main was not moved") {
			t.Errorf("%s: :main moved or the skip is not logged; log:\n%s\noutput:\n%s", name, log, out)
		}
		for _, r := range ciRepos(cfg) {
			if !strings.Contains(log, "docker push "+r+":"+ciSHA) {
				t.Errorf("%s: %s:<sha> is not pushed", name, r)
			}
		}
	}
}

// Every step that logs in, pushes or asks for main's head runs only on a push to main: a pull request pushes nothing.
func TestCIPushesNothingOnPullRequests(t *testing.T) {
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatal(err)
		}
		w := renderedCI(t, cfg)
		if _, ok := w.On["pull_request"]; !ok {
			t.Fatalf("%s: ci.yml does not run on pull_request", name)
		}
		pushing := 0
		for job, j := range w.Jobs {
			for _, s := range j.Steps {
				if !strings.Contains(s.Run, "docker push") && !strings.Contains(s.Run, "docker login") && !strings.Contains(s.Run, "gh api") {
					continue
				}
				pushing++
				if s.If != pushCondition {
					t.Errorf("%s: %s step %q runs if %q, want %q", name, job, s.Name, s.If, pushCondition)
				}
			}
		}
		if pushing == 0 {
			t.Errorf("%s: no step pushes", name)
		}
	}
}

// backup: false drops the manifest's backup entry from the snippet and the skeleton (spec 2026-12-09 G9).
func TestBackupFalseOmitsBackup(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(kitPath, "..", "testdata", "configs", "api-mcp-local-nobackup.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backup == nil || *cfg.Backup {
		t.Fatal("api-mcp-local-nobackup.yaml does not set backup: false")
	}
	got := backupPlaces(t, cfg)
	for where, text := range got {
		if strings.Contains(text, "backup:") {
			t.Errorf("%s still declares backup", where)
		}
		if !strings.Contains(text, "volumes: {data: /data}") {
			t.Errorf("%s lost the data volume", where)
		}
	}
}

// Unset or true, backup keeps the v1.0.0 entry, and every file renders the same bytes.
func TestBackupDefaultUnchanged(t *testing.T) {
	want := "backup:\n  - {volume: data, sqlite: reports.db, uid: 10001}\n"
	unset, err := ParseConfig([]byte(baseConfig))
	if err != nil {
		t.Fatal(err)
	}
	set, err := ParseConfig([]byte(baseConfig + "backup: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	for where, text := range backupPlaces(t, unset) {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q", where, want)
		}
	}
	a, err := Render(unset)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Render(set)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != len(b) {
		t.Fatalf("backup: true renders %d files, unset %d", len(b), len(a))
	}
	for i := range a {
		if a[i].Path != b[i].Path || !bytes.Equal(a[i].Data, b[i].Data) {
			t.Errorf("%s differs between backup unset and backup: true", a[i].Path)
		}
	}
}

// backupPlaces renders the API manifest snippet and the platform-tenant.yml skeleton.
func backupPlaces(t *testing.T, cfg Config) map[string]string {
	t.Helper()
	snippet, err := parts["api"].Manifest(cfg)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(files, func(f File) bool { return f.Path == ManifestFile })
	if i < 0 {
		t.Fatal(ManifestFile + " is not generated")
	}
	return map[string]string{"api manifest snippet": string(snippet), "platform-tenant.yml": string(files[i].Data)}
}

// check reads retired_roles as serve does: a role both kept and retired is refused (spec 2026-12-09 6.9).
func TestCheckRefusesARoleBothKeptAndRetired(t *testing.T) {
	dir := newRepo(t, baseConfig)
	path := filepath.Join(dir, filepath.FromSlash(RolesFile))
	appendTo(t, path, "retired_roles: [member]\n")
	want := RolesFile + `: role "member" is under both roles and retired_roles; remove it from one`
	if problems, err := Check(dir); err != nil || !slices.Contains(problems, want) {
		t.Fatalf("problems %v, err %v; want %q", problems, err, want)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Replace(b, []byte("retired_roles: [member]"), []byte("retired_roles: [former]"), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("a role only retired: problems %v, err %v", problems, err)
	}
}
