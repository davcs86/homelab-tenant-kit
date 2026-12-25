package scaffold

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var uiConfig = strings.Replace(baseConfig, "parts: [api]", "parts: [api, ui]", 1)

// uiPaths are files the UI part must generate, kit-owned and tenant-owned.
var uiPaths = []string{
	"ui/Dockerfile", "ui/vite.config.ts", "ui/tsconfig.json", "ui/src/hooks.server.ts", "ui/src/env.ts",
	"ui/src/lib/server/api.ts", "ui/src/routes/login/+page.svelte", "ui/src/routes/logout/+server.ts",
	"ui/src/routes/(app)/account/+page.svelte", "ui/src/routes/healthz/+server.ts",
	"ui/src/routes/healthz/api/+server.ts", "ui/src/routes/favicon.ico/+server.ts", "ui/src/routes/api/session/+server.ts", "ui/playwright.config.ts", "ui/playwright.visual.config.ts",
	"ui/e2e/auth.spec.ts", "ui/e2e/theme.spec.ts", "ui/e2e/nojs.spec.ts", "ui/e2e/report-skips.ts",
	"ui/e2e/a11y.spec.ts", "ui/e2e/views.ts", "ui/e2e/palette.spec.ts", "ui/e2e/targets.spec.ts", "ui/e2e/shell.spec.ts",
	"ui/e2e/visual/pages.visual.spec.ts", "ui/package.json", "ui/src/app.html", "ui/src/routes/(app)/+page.svelte",
	"ui/src/lib/gen/reports/v1/reports_pb.ts", "ui/README.md", "scripts/ui-e2e.sh", "scripts/ui-smoke.sh",
}

// adminPages are the kit-owned pages over AdminService and AccessTokenService, with their end-to-end tests.
var adminPages = []string{
	"ui/src/routes/(app)/admin/users/+page.server.ts", "ui/src/routes/(app)/admin/users/+page.svelte",
	"ui/src/routes/(app)/admin/roles/+page.server.ts", "ui/src/routes/(app)/admin/roles/+page.svelte",
	"ui/src/routes/(app)/account/tokens/+page.server.ts", "ui/src/routes/(app)/account/tokens/+page.svelte",
	"ui/src/routes/(app)/account/tokens/new/+page.server.ts", "ui/src/routes/(app)/account/tokens/new/+page.svelte",
	"ui/e2e/admin.spec.ts", "ui/e2e/tokens.spec.ts",
}

// passwordPages are the kit-owned pages that give a local user a password, which open in a sheet over the users
// page: rendered with local among identity only.
var passwordPages = []string{
	"ui/src/routes/(app)/admin/users/new/+page.server.ts", "ui/src/routes/(app)/admin/users/new/+page.svelte",
	"ui/src/routes/(app)/admin/users/[id]/password/+page.server.ts",
	"ui/src/routes/(app)/admin/users/[id]/password/+page.svelte",
}

func manifestOf(t *testing.T, dir string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestUIPartGeneratesTheUI(t *testing.T) {
	dir := newRepo(t, uiConfig)
	tree := snapshot(t, dir)
	for _, p := range slices.Concat(uiPaths, adminPages, passwordPages) {
		if _, ok := tree[filepath.FromSlash(p)]; !ok {
			t.Errorf("parts [api, ui] did not generate %s", p)
		}
	}
	if !strings.Contains(tree["buf.gen.yaml"].data, "protoc-gen-es") {
		t.Error("buf.gen.yaml does not generate TypeScript for the UI")
	}
	pkg := tree[filepath.FromSlash(UIPackageFile)].data
	for _, name := range []string{"@hom3lab/tenant-kit-server", "@hom3lab/tenant-kit-ui"} {
		if !strings.Contains(pkg, `"`+name+`": "0.0.0"`) {
			t.Errorf("%s does not pin %s at the kit version 0.0.0", UIPackageFile, name)
		}
	}
	for _, forbidden := range []string{"file:", "link:", "workspace:", kitPath} {
		if strings.Contains(pkg, forbidden) {
			t.Errorf("%s holds %q: the generated UI installs the published packages only", UIPackageFile, forbidden)
		}
	}
	// pnpm.overrides may pin a third-party package to an exact published version (acorn: 8.19.1 breaks the Svelte
	// parse of svelte-sonner's Toaster.svelte); it never redirects the kit's own packages.
	var parsed struct {
		Pnpm struct {
			Overrides map[string]string `json:"overrides"`
		} `json:"pnpm"`
	}
	if err := json.Unmarshal([]byte(pkg), &parsed); err != nil {
		t.Fatalf("%s: %v", UIPackageFile, err)
	}
	exact := regexp.MustCompile(`^\d+\.\d+\.\d+$`)
	for name, version := range parsed.Pnpm.Overrides {
		if strings.HasPrefix(name, "@hom3lab/") || !exact.MatchString(version) {
			t.Errorf("%s overrides %s with %q: only a third-party package, at an exact published version", UIPackageFile, name, version)
		}
	}
	if got := parsed.Pnpm.Overrides["acorn"]; got != "8.19.0" {
		t.Errorf("%s pins acorn at %q, want 8.19.0 (8.19.1 breaks the UI build)", UIPackageFile, got)
	}

	m := manifestOf(t, dir)
	routes, _ := m["routes"].(map[string]any)
	if len(routes) != 1 || routes["ui"] == nil {
		t.Fatalf("routes %v, want the ui route only", routes)
	}
	if svc := routes["ui"].(map[string]any)["service"]; svc != "ui" {
		t.Fatalf("the ui route goes to service %v", svc)
	}
	ui, _ := m["services"].(map[string]any)["ui"].(map[string]any)
	env, _ := ui["env"].(map[string]any)
	for k, v := range map[string]string{
		"INTERNAL_API_TOKEN": "${secret.internal_api_token}",
		"API_BASE_URL":       "http://${service.api.host}:8080",
		"ORIGIN":             "${route.ui.origin}",
	} {
		if env[k] != v {
			t.Errorf("services.ui.env.%s = %v, want %s", k, env[k], v)
		}
	}
	if images, _ := m["images"].(map[string]any); images["ui"] == nil {
		t.Error("the manifest has no ui image")
	}
	if err := CheckManifest(dir); err != nil {
		t.Fatal(err)
	}
}

func TestAPIOnlyGeneratesNoUI(t *testing.T) {
	dir := newRepo(t, baseConfig)
	tree := snapshot(t, dir)
	main := tree[filepath.Join("api", "cmd", "reports-api", "main.go")].data
	for _, mount := range []string{"NewSessionServiceHandler", "NewAdminServiceHandler", "NewAccessTokenServiceHandler"} {
		if !strings.Contains(main, mount) {
			t.Errorf("an API-only main.go does not serve %s", strings.TrimSuffix(strings.TrimPrefix(mount, "New"), "Handler"))
		}
	}
	for p := range tree {
		if strings.HasPrefix(p, "ui"+string(filepath.Separator)) || strings.HasPrefix(p, filepath.Join("scripts", "ui-")) {
			t.Errorf("parts [api] generated %s", p)
		}
	}
	m := manifestOf(t, dir)
	if m["routes"] != nil {
		t.Errorf("an API-only manifest has routes: %v", m["routes"])
	}
	if m["services"].(map[string]any)["ui"] != nil || m["images"].(map[string]any)["ui"] != nil {
		t.Error("an API-only manifest has a ui service or image")
	}
	b, err := os.ReadFile(filepath.Join(dir, "buf.gen.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("protoc-gen-es")) {
		t.Error("an API-only buf.gen.yaml generates TypeScript")
	}
}

func TestAddUIMatchesNew(t *testing.T) {
	added := newRepo(t, baseConfig)
	var out bytes.Buffer
	if err := Add(context.Background(), added, "ui", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "${route.ui.origin}") {
		t.Fatalf("add ui did not print the ui manifest entries:\n%s", out.String())
	}
	fresh := newRepo(t, uiConfig)
	want, got := snapshot(t, fresh), snapshot(t, added)
	// add never edits the tenant's manifest; it prints what to merge.
	delete(want, ManifestFile)
	delete(got, ManifestFile)
	if d := diffTrees(want, got); len(d) > 0 {
		t.Fatalf("add ui and new with [api, ui] differ:\n%s", strings.Join(d, "\n"))
	}

	problems, err := Check(added)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{"images.ui", "routes.ui", "services.ui"} {
		if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, entry) }) {
			t.Errorf("before the merge, problems %v do not name %s", problems, entry)
		}
	}
	manifest, err := os.ReadFile(filepath.Join(fresh, ManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(added, ManifestFile), manifest, 0o644); err != nil {
		t.Fatal(err)
	}
	if problems, err := Check(added); err != nil || len(problems) > 0 {
		t.Fatalf("after the merge: problems %v, err %v", problems, err)
	}
}

func TestCheckCoversUIFiles(t *testing.T) {
	dir := newRepo(t, uiConfig)
	tenantFile := filepath.Join(dir, "ui", "src", "routes", "(app)", "+page.svelte")
	appendTo(t, tenantFile, "\n<p>A tenant edit.</p>\n")
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after a tenant edit: problems %v, err %v", problems, err)
	}
	for _, kitFile := range []string{
		filepath.Join("ui", "src", "hooks.server.ts"),
		filepath.Join("ui", "src", "routes", "login", "+page.svelte"),
		filepath.Join("ui", "Dockerfile"),
		filepath.FromSlash("ui/src/routes/(app)/admin/users/+page.server.ts"),
		filepath.FromSlash("ui/src/routes/(app)/account/tokens/+page.svelte"),
	} {
		full := filepath.Join(dir, kitFile)
		before, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		appendTo(t, full, "\n")
		problems, err := Check(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, kitFile) }) {
			t.Errorf("problems %v do not name %s", problems, kitFile)
		}
		if err := os.WriteFile(full, before, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	pkg := filepath.Join(dir, filepath.FromSlash(UIPackageFile))
	b, err := os.ReadFile(pkg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pkg, bytes.Replace(b, []byte(`"@hom3lab/tenant-kit-ui": "0.0.0"`), []byte(`"@hom3lab/tenant-kit-ui": "^0.0.0"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, "@hom3lab/tenant-kit-ui") }) {
		t.Fatalf("problems %v do not name the unpinned kit package", problems)
	}
}

func TestUpgradeMovesTheUIKitPackages(t *testing.T) {
	dir := newRepo(t, uiConfig)
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(UIPackageFile)))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"@hom3lab/tenant-kit-server", "@hom3lab/tenant-kit-ui"} {
		if !bytes.Contains(b, []byte(`"`+name+`": "0.0.1"`)) {
			t.Errorf("after upgrade, %s does not pin %s at 0.0.1:\n%s", UIPackageFile, name, b)
		}
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}
}

// TestRuntimeBasesAreTheKitPins: every generated Dockerfile's final stage runs on the kit's pinned base.
func TestRuntimeBasesAreTheKitPins(t *testing.T) {
	want := map[string]string{"api/Dockerfile": apiRuntimeImage, "ui/Dockerfile": uiRuntimeImage}
	seen := map[string]bool{}
	for name, dir := range generatedRepos(t) {
		for p, image := range want {
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
			if os.IsNotExist(err) {
				continue
			} else if err != nil {
				t.Fatal(err)
			}
			seen[p] = true
			if got := runtimeBase(b); got != image {
				t.Errorf("%s: %s runs on %q, want the kit's %q", name, p, got, image)
			}
		}
	}
	for p := range want {
		if !seen[p] {
			t.Errorf("no covering configuration generates %s", p)
		}
	}
	for _, image := range []string{apiRuntimeImage, uiRuntimeImage} {
		if !strings.Contains(image, "@sha256:") {
			t.Errorf("%s is not pinned by digest", image)
		}
	}
	// The UI runs on the Node the codegen image pins.
	codegen, err := os.ReadFile(filepath.Join(kitPath, "..", "codegen", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(codegen, []byte("\nFROM "+uiRuntimeImage+"\n")) {
		t.Errorf("codegen/Dockerfile does not use %s", uiRuntimeImage)
	}
}

// runtimeBase is the image of a Dockerfile's last FROM line.
func runtimeBase(dockerfile []byte) string {
	base := ""
	for _, line := range strings.Split(string(dockerfile), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && strings.EqualFold(f[0], "FROM") {
			base = f[1]
		}
	}
	return base
}

// A package.json a tenant has reshaped: other keys first, two-space indent, and kit packages outside the pins.
const reshapedPackage = `{
  "name": "reports-ui",
  "pnpm": {"overrides": {"@hom3lab/tenant-kit-ui": "file:vendor/kit-ui.tgz"}},
  "peerDependencies": { "@hom3lab/tenant-kit-server" : "^0.0.0" },
  "dependencies": {"@hom3lab/tenant-kit-server":   "0.0.0", "zod": "4.0.0"},
  "devDependencies": {
    "vite": "8.3.8",
    "@hom3lab/tenant-kit-ui": "0.0.0"
  }
}
`

func writeUIPackage(t *testing.T, dir, text string) string {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(UIPackageFile))
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUpgradeChangesOnlyTheKitPins(t *testing.T) {
	dir := newRepo(t, uiConfig)
	p := writeUIPackage(t, dir, reshapedPackage)
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(reshapedPackage, `"@hom3lab/tenant-kit-server":   "0.0.0"`, `"@hom3lab/tenant-kit-server":   "0.0.1"`, 1)
	want = strings.Replace(want, `"@hom3lab/tenant-kit-ui": "0.0.0"`, `"@hom3lab/tenant-kit-ui": "0.0.1"`, 1)
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Fatalf("after upgrade, %s is\n%s\nwant\n%s", UIPackageFile, got, want)
	}
}

func TestBadUIPackageStopsAddAndUpgrade(t *testing.T) {
	missing := strings.Replace(reshapedPackage, `,
    "@hom3lab/tenant-kit-ui": "0.0.0"`, "", 1)
	for name, text := range map[string]string{
		"invalid JSON":    `{"devDependencies": {"@hom3lab/tenant-kit-ui": "0.0.0",}}`,
		"a pin is absent": missing,
	} {
		t.Run(name, func(t *testing.T) {
			for verb, run := range map[string]func(dir string) error{
				"upgrade": func(dir string) error { return Upgrade(context.Background(), dir, "v0.0.1") },
				"add":     func(dir string) error { return Add(context.Background(), dir, "testpart", io.Discard) },
			} {
				dir := newRepo(t, uiConfig)
				writeUIPackage(t, dir, text)
				before := snapshot(t, dir)
				err := run(dir)
				if err == nil || !strings.Contains(err.Error(), UIPackageFile) {
					t.Errorf("%s: err %v, want one naming %s", verb, err, UIPackageFile)
				}
				if d := diffTrees(before, snapshot(t, dir)); len(d) > 0 {
					t.Errorf("a refused %s changed files:\n%s", verb, strings.Join(d, "\n"))
				}
			}
		})
	}
}

// TestUISnippetMatchesNew: the entries `add ui` asks for are the ones `new` writes for the UI.
func TestUISnippetMatchesNew(t *testing.T) {
	cfg, err := ParseConfig([]byte(uiConfig))
	if err != nil {
		t.Fatal(err)
	}
	b, err := partManifest(cfg, "ui")
	if err != nil {
		t.Fatal(err)
	}
	var snippet map[string]map[string]any
	if err := yaml.Unmarshal(b, &snippet); err != nil {
		t.Fatal(err)
	}
	fresh := manifestOf(t, newRepo(t, uiConfig))
	for _, section := range []string{"images", "routes", "services"} {
		got := fresh[section].(map[string]any)["ui"]
		if want := snippet[section]["ui"]; !reflect.DeepEqual(want, got) {
			t.Errorf("%s.ui: add prints %v, new writes %v", section, want, got)
		}
	}
	if len(snippet) != 3 {
		t.Errorf("the snippet has sections %v, want images, routes and services", slices.Collect(maps.Keys(snippet)))
	}
}

// A tenant generated before the admin pages existed gets them from upgrade, and check then passes.
func TestUpgradeAddsTheAdminPages(t *testing.T) {
	dir := newRepo(t, uiConfig)
	sum := filepath.Join(dir, SumFile)
	b, err := os.ReadFile(sum)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(b), "\n") {
		if !slices.ContainsFunc(adminPages, func(p string) bool { return strings.HasSuffix(line, "  "+p) }) {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(sum, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, p := range adminPages {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Fatal(err)
		}
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range adminPages {
		if !slices.Contains(problems, filepath.FromSlash(p)+": missing") {
			t.Errorf("check does not report %s missing: %v", p, problems)
		}
	}
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}
	for _, p := range adminPages {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil || !bytes.Contains(b, []byte(Header)) {
			t.Errorf("upgrade did not write %s as a kit file: %v", p, err)
		}
	}
}

// TestPasswordPagesNeedLocalIdentity: Add user and Reset password are rendered with local among identity, and only
// then; the users page links to them only then, and every UI posts its forms without JavaScript (the no-js project).
// visualProjects are the design system's three widths in both themes (OQ-12): v1.1's four keep their names and sizes.
var visualProjects = []string{"light", "dark", "desktop-light", "desktop-dark", "phone-light", "phone-dark"}

// TestKitViewsAndVisualProjects: the views a11y.spec.ts and targets.spec.ts visit name the password pages and sheets
// exactly where they render; the visual configuration has the six projects, which generated-ui-smoke.sh expects
// baselines for and a new tenant's README names.
func TestKitViewsAndVisualProjects(t *testing.T) {
	projectName := regexp.MustCompile(`name: '([^']+)', use: \{ viewport: \{ width: (\d+)`)
	for name, config := range map[string]string{
		"local":     uiConfig,
		"local+sso": strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1),
		"sso":       strings.Replace(uiConfig, "identity: [local]", "identity: [sso]", 1),
		"ldap":      strings.Replace(uiConfig, "identity: [local]", "identity: [ldap]", 1),
	} {
		t.Run(name, func(t *testing.T) {
			files := rendered(t, config)
			local := strings.HasPrefix(name, "local")
			views := string(files["ui/e2e/views.ts"])
			for _, title := range []string{"/admin/users/new", "/admin/users/[id]/password", "the Add user sheet",
				"the Reset password sheet", "the Roles sheet"} {
				if strings.Contains(views, "title: '"+title+"'") != local {
					t.Errorf("views.ts lists %s: %t, want %t", title, !local, local)
				}
			}
			for _, title := range []string{"/login", "/account/tokens/new", "/admin/roles", "the More sheet",
				"the Change theme sheet", "the Create token sheet", "the Revoke token dialog"} {
				if !strings.Contains(views, "title: '"+title+"'") {
					t.Errorf("views.ts does not list %s", title)
				}
			}
			var got []string
			widths := map[string]string{}
			for _, m := range projectName.FindAllStringSubmatch(string(files["ui/playwright.visual.config.ts"]), -1) {
				got = append(got, m[1])
				widths[m[1]] = m[2]
			}
			if !slices.Equal(got, visualProjects) {
				t.Errorf("visual projects %v, want %v", got, visualProjects)
			}
			for project, width := range map[string]string{"light": "1280", "dark": "1280", "desktop-light": "980",
				"desktop-dark": "980", "phone-light": "390", "phone-dark": "390"} {
				if widths[project] != width {
					t.Errorf("visual project %s is %s px wide, want %s", project, widths[project], width)
				}
			}
			readme := string(files["ui/README.md"])
			for _, project := range visualProjects {
				if !strings.Contains(readme, "`"+project+"`") {
					t.Errorf("ui/README.md does not name the visual project %s", project)
				}
			}
		})
	}
	smoke := read(t, filepath.Join(kitPath, ".."), "scripts/generated-ui-smoke.sh")
	if want := "for project in " + strings.Join(visualProjects, " ") + "; do"; !strings.Contains(smoke, want) {
		t.Errorf("generated-ui-smoke.sh does not check the baselines of every visual project: want %q", want)
	}
}

func TestPasswordPagesNeedLocalIdentity(t *testing.T) {
	for name, config := range map[string]string{
		"local":     uiConfig,
		"local+sso": strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1),
		"sso":       strings.Replace(uiConfig, "identity: [local]", "identity: [sso]", 1),
		"ldap":      strings.Replace(uiConfig, "identity: [local]", "identity: [ldap]", 1),
	} {
		t.Run(name, func(t *testing.T) {
			files := rendered(t, config)
			local := strings.HasPrefix(name, "local")
			for _, p := range passwordPages {
				if (files[p] != nil) != local {
					t.Errorf("%s rendered: %t, want %t", p, files[p] != nil, local)
				}
			}
			users := string(files["ui/src/routes/(app)/admin/users/+page.svelte"])
			if strings.Contains(users, `addUserHref="/admin/users/new"`) != local {
				t.Errorf("the users page links to Add user: %t, want %t", !local, local)
			}
			if !strings.Contains(string(files["ui/playwright.config.ts"]), "name: 'no-js'") ||
				!strings.Contains(string(files["scripts/ui-e2e.sh"]), "--project no-js") {
				t.Error("the no-js project is not run by scripts/ui-e2e.sh")
			}
		})
	}
}

// TestUITsconfigLeavesTheServiceWorkerOut (kit v1.4.2, Phase 6 Task B9): ui/tsconfig.json types src/ with DOM, so it
// leaves out what SvelteKit takes as the service worker (kit.files.serviceWorker, src/service-worker: the directory,
// or the one file src/service-worker.<ext>), as svelte-kit sync asks (tsconfig_invalid); the worker is typed by its own
// tsconfig.json, extending $app/tsconfig/service-worker. Kit CI's api-ui-local-sso-v14 overlay has such a worker, which
// pnpm check refuses with DOM types.
func TestUITsconfigLeavesTheServiceWorkerOut(t *testing.T) {
	var tsconfig struct {
		Include, Exclude []string
	}
	// Its first line is the kit's header comment, which TypeScript allows and JSON does not.
	_, body, _ := bytes.Cut(rendered(t, uiConfig)["ui/tsconfig.json"], []byte("\n"))
	if err := json.Unmarshal(body, &tsconfig); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(tsconfig.Include, "src") {
		t.Errorf("include %q does not hold src", tsconfig.Include)
	}
	if want := []string{"src/service-worker", "src/service-worker.*"}; !slices.Equal(tsconfig.Exclude, want) {
		t.Errorf("exclude %q, want %q", tsconfig.Exclude, want)
	}
}

// SvelteKit keeps the data of a link that was only touched or hovered with no time limit, so a page opened hours later
// would show it: only a link's code is fetched early. "off" is no value of SvelteKit 3's.
func TestUILinksNeverFetchDataEarly(t *testing.T) {
	const want = `<body data-sveltekit-preload-code="hover" data-sveltekit-preload-data="false">`
	if html := string(rendered(t, uiConfig)["ui/src/app.html"]); !strings.Contains(html, want) {
		t.Errorf("ui/src/app.html lacks %s:\n%s", want, html)
	}
}

// TestSignInReturnsToTheAskedPage (kit v1.4.2, Phase 6 Task B9): an anonymous GET of a page that needs a session
// goes to /login with the page as next, and each way of signing in returns there only through the server's
// safeReturnTo (a path of this app outside /auth/, else /): the password action, the page's own post with JavaScript,
// and single sign-on's start, whose callback already returns to the flow's path. The end-to-end specs (auth.spec.ts,
// nojs.spec.ts, sso.spec.ts) check the round trip and protocol-relative, backslash, absolute and /auth/ targets.
func TestSignInReturnsToTheAskedPage(t *testing.T) {
	for name, config := range map[string]string{
		"local":         uiConfig,
		"local and sso": strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1),
		"sso":           strings.Replace(uiConfig, "identity: [local]", "identity: [sso]", 1),
		"ldap":          strings.Replace(uiConfig, "identity: [local]", "identity: [ldap]", 1),
	} {
		t.Run(name, func(t *testing.T) {
			files := rendered(t, config)
			has := func(path string, want ...string) {
				t.Helper()
				for _, w := range want {
					if !strings.Contains(string(files[path]), w) {
						t.Errorf("%s lacks %q", path, w)
					}
				}
			}
			has("ui/src/hooks.server.ts", "redirect(303, toLogin(event.request.method, event.url));",
				"method === 'GET' && asked !== '/' ? `/login?next=${encodeURIComponent(asked)}` : '/login'")
			has("ui/src/routes/login/+page.svelte", "page.url.searchParams.get('next')")
			has("ui/e2e/auth.spec.ts", "with the page asked for as next")
			if strings.Contains(name, "sso") {
				has("ui/src/routes/auth/login/+server.ts", "oidc.start(event, 'login', event.url.searchParams.get('next'))")
				has("ui/src/routes/login/+page.svelte", "form.action = `/auth/login${query}`;", "ssoAction={`/auth/login${query}`}")
				has("ui/e2e/sso.spec.ts", "single sign-on returns to the page asked for")
			}
			if name != "sso" {
				has("ui/src/routes/login/+page.server.ts",
					"redirect(303, safeReturnTo(event.url.searchParams.get('next'), server().env.origin));")
				has("ui/src/routes/login/+page.svelte", "fetch(`/login${query}`")
				has("ui/e2e/auth.spec.ts", "signing in returns to the page asked for, and never leaves the app")
				has("ui/e2e/nojs.spec.ts", "the sign-in form returns to the page asked for")
			}
		})
	}
}

// A test that means "signed out" ends the session on the server (env.ts's endSession, the offline sample's own). Cookies
// cleared in the browser leave the session open, and with sessions.sliding an answer in flight sets its cookie again.
func TestE2ESpecsNeverClearTheBrowsersCookies(t *testing.T) {
	specs := 0
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		files, err := Render(cfg)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range files {
			if !strings.HasPrefix(f.Path, "ui/e2e/") {
				continue
			}
			specs++
			if strings.Contains(string(f.Data), "clearCookies(") {
				t.Errorf("%s: %s clears the browser's cookies; end the session with endSession", name, f.Path)
			}
		}
	}
	if specs == 0 {
		t.Error("no covering configuration renders a file under ui/e2e/")
	}
}
