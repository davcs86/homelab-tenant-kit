package scaffold

import (
	"context"
	"crypto/sha256"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// offlineConfig is a UI tenant with ui.offline (spec 2026-12-15 §1).
var offlineConfig = uiConfig + "ui: {offline: true}\n"

// offlineKitFiles and offlineTenantFiles are what ui.offline adds (spec 2026-12-15 §2, §3, Task 8).
var (
	offlineKitFiles = []string{
		"ui/src/service-worker/index.ts",
		"ui/src/service-worker/kit.ts",
		"ui/src/service-worker/tsconfig.json",
		"ui/src/lib/offline/routes.ts",
		"ui/src/lib/offline/route-pattern.ts",
		"ui/src/lib/offline/sign-out.ts",
		"ui/src/lib/offline/storage-lost.ts",
		"ui/src/lib/offline/client.ts",
		"ui/src/lib/offline/SyncHost.svelte",
		"ui/src/lib/server/offline.ts",
		"ui/src/routes/(offline)/+layout.ts",
		"ui/src/routes/(offline)/+layout.svelte",
		"ui/src/routes/(offline)/offline/sync/+page.svelte",
		"ui/src/routes/(offline)/offline/shell/+page.svelte",
		"ui/src/routes/offline/identity/+server.ts",
		"ui/src/routes/offline/outbox/+server.ts",
		"ui/src/routes/offline/page/+page.svelte",
		"ui/src/routes/offline/page/+page.ts",
		"ui/src/routes/manifest.webmanifest/+server.ts",
		"ui/e2e/offline.spec.ts",
		"ui/e2e/offline-unit.spec.ts",
	}
	offlineTenantFiles = []string{
		"ui/src/lib/slots/worker.ts",
		"ui/src/lib/offline/collections.ts",
		"ui/src/lib/offline/app.ts",
		"ui/static/icons/icon-192.png",
		"ui/static/icons/icon-512.png",
		"ui/static/icons/maskable-512.png",
	}
)

// ui.offline needs the ui part, as every ui key does.
func TestOfflineNeedsUI(t *testing.T) {
	for _, v := range []string{"true", "false"} {
		_, err := ParseConfig([]byte(baseConfig + "ui: {offline: " + v + "}\n"))
		if err == nil || !strings.Contains(err.Error(), "ui.offline is set but parts has no ui") {
			t.Errorf("offline %s without ui: %v", v, err)
		}
	}
	if _, err := ParseConfig([]byte(offlineConfig)); err != nil {
		t.Errorf("offline with ui: %v", err)
	}
}

// Without the key nothing of the set is rendered, and false renders as unset. The add-offline-screen skill is vendored
// into every tenant, as every kit skill is (TestNewVendorsTheKitSkills).
func TestOfflineOffRendersNoOfflineFiles(t *testing.T) {
	off := rendered(t, uiConfig)
	for p := range off {
		if p == ".agents/skills/add-offline-screen/SKILL.md" {
			continue
		}
		if strings.Contains(p, "offline") || strings.Contains(p, "service-worker") {
			t.Errorf("a tenant without ui.offline renders %s", p)
		}
	}
	for p, b := range rendered(t, uiConfig+"ui: {offline: false}\n") {
		if string(off[p]) != string(b) {
			t.Errorf("ui.offline false changes %s", p)
		}
	}
	if strings.Contains(string(off["buf.gen.yaml"]), "emit=ts") {
		t.Error("buf.gen.yaml emits permissions.gen.ts into the UI without ui.offline")
	}
}

// With the key: the kit-owned and tenant-owned files, the generated replay list in the UI, the Layout slot's
// SyncStatus, the layout's sync prop and the manifest's body_limit.
func TestOfflineOnRendersTheSet(t *testing.T) {
	cfg, err := ParseConfig([]byte(offlineConfig))
	if err != nil {
		t.Fatal(err)
	}
	all, err := Render(cfg)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]File{}
	for _, f := range all {
		files[f.Path] = f
	}
	for _, c := range []struct {
		paths []string
		owner Owner
	}{{offlineKitFiles, Kit}, {offlineTenantFiles, Tenant}} {
		for _, p := range c.paths {
			f, ok := files[p]
			switch {
			case !ok:
				t.Errorf("%s is not rendered", p)
			case f.Owner != c.owner:
				t.Errorf("%s has owner %v, want %v", p, f.Owner, c.owner)
			case c.owner == Kit && !strings.Contains(strings.SplitN(string(f.Data), "\n", 2)[0], Header):
				t.Errorf("%s does not open with the kit header", p)
			}
		}
	}
	for _, p := range offlineTenantFiles {
		if tenantFileSince(p) != "v1.5.0" {
			t.Errorf("tenantFilesSince lists %s at %s, want v1.5.0", p, tenantFileSince(p))
		}
	}
	for _, icon := range []string{"ui/static/icons/icon-192.png", "ui/static/icons/icon-512.png", "ui/static/icons/maskable-512.png"} {
		if !strings.HasPrefix(string(files[icon].Data), "\x89PNG\r\n\x1a\n") {
			t.Errorf("%s is not a PNG", icon)
		}
	}
	has := func(p string, texts ...string) {
		t.Helper()
		for _, text := range texts {
			if !strings.Contains(string(files[p].Data), text) {
				t.Errorf("%s lacks %q", p, text)
			}
		}
	}
	has("buf.gen.yaml", "opt: [module=github.com/example/reports/gen, emit=ts]\n    out: ui/src/lib/gen")
	// The store is opened for the user the server rendered the page for.
	has("ui/src/routes/(app)/+layout.server.ts", "user: { id: user.id, username: user.username, roles: user.roles }")
	has("ui/src/routes/(app)/+layout.svelte", "<SyncHost bind:sync userId={data.user.id} />", " {sync}")
	has("ui/src/lib/slots/Layout.svelte", "<SyncStatus status={sync.status} href={sync.href} onopen={sync.open} />", "onSignOut={sync?.signOut}")
	has("platform-tenant.yml", "ui: {service: ui, port: 3000, body_limit: 64KB}")
	has("ui/src/service-worker/index.ts", "import './kit.js';\nimport '../lib/slots/worker.js';")
	has("ui/src/hooks.server.ts", "'/offline/shell',", "'/offline/page',", "'/manifest.webmanifest'",
		"This screen needs JavaScript", `<link rel="manifest" href="/manifest.webmanifest" />`)
	has("ui/e2e/nojs.spec.ts", "This screen needs JavaScript")
	if err := ValidateManifest(files["platform-tenant.yml"].Data); err != nil {
		t.Error(err)
	}
	// The worker calls skipWaiting only when the page asks for it.
	if n := strings.Count(string(files["ui/src/service-worker/kit.ts"].Data), "skipWaiting"); n != 1 {
		t.Errorf("the worker names skipWaiting %d times, want once (on the activate message)", n)
	}
}

// The hooks (every tenant): a request without a session under /api/, or to /offline/identity or /offline/outbox, gets
// 401, not the redirect; every other path, /offline/sync included, still redirects to /login. A ui.public_paths entry
// still admits its path, since PUBLIC is tested first.
func TestHooksAnswer401ForApiAndTheOutboxRoutes(t *testing.T) {
	const rule = "if (path.startsWith('/api/') || path === '/offline/identity' || path === '/offline/outbox')\n\t\t\treturn new Response(null, { status: 401 });"
	for _, config := range []string{uiConfig, uiConfig + "ui: {public_paths: ['/api/open', '/api/shared/*']}\n", offlineConfig} {
		hooks := string(rendered(t, config)["ui/src/hooks.server.ts"])
		at := strings.Index(hooks, rule)
		if at < 0 {
			t.Fatalf("hooks.server.ts lacks %q:\n%s", rule, hooks)
		}
		public := strings.Index(hooks, "PUBLIC.has(path)")
		redirect := strings.Index(hooks, "redirect(303, toLogin(event.request.method, event.url));")
		if public < 0 || public > at || at > redirect {
			t.Errorf("the 401 rule must follow the public check and come before the redirect:\n%s", hooks)
		}
	}
	hooks := string(rendered(t, uiConfig+"ui: {public_paths: ['/api/open']}\n")["ui/src/hooks.server.ts"])
	if !strings.Contains(hooks, "\t'/api/open'\n]);") {
		t.Errorf("hooks.server.ts lacks the public path /api/open:\n%s", hooks)
	}
	if off := string(rendered(t, uiConfig)["ui/src/hooks.server.ts"]); strings.Contains(off, "/offline/shell") ||
		strings.Contains(off, "noscript") || strings.Contains(off, "manifest") {
		t.Error("hooks.server.ts carries ui.offline's paths or notice without the key")
	}
}

// Who is signed in (KIT-66): the route answers 401 itself, since ui.public_paths can admit an anonymous visitor to it,
// sends the username alone and lets nobody store an answer.
func TestSessionRouteAnswersTheUsernameAndIsNeverStored(t *testing.T) {
	const route = "ui/src/routes/api/session/+server.ts"
	for _, config := range []string{uiConfig, uiConfig + "ui: {public_paths: ['/api/*']}\n", offlineConfig} {
		got := string(rendered(t, config)[route])
		for _, text := range []string{
			"const headers = { 'cache-control': 'no-store' };",
			"if (user === null) return new Response(null, { status: 401, headers });",
			"return json({ username: user.username }, { headers });",
		} {
			if !strings.Contains(got, text) {
				t.Errorf("%s lacks %q:\n%s", route, text, got)
			}
		}
	}
	if _, ok := rendered(t, baseConfig)[route]; ok {
		t.Errorf("a tenant without a UI renders %s", route)
	}
}

// checkHas fails unless one of Check's problems contains want.
func checkHas(t *testing.T, dir, want string) {
	t.Helper()
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, want) }) {
		t.Errorf("check does not say %q: %v", want, problems)
	}
}

func checkClean(t *testing.T, dir string) {
	t.Helper()
	problems, err := Check(dir)
	if err != nil || len(problems) > 0 {
		t.Fatalf("check: %v %v", problems, err)
	}
}

func writeTenantFile(t *testing.T, dir, p, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// An (offline) route takes no data from the server: check refuses server files anywhere under the group.
func TestCheckRefusesServerFilesUnderOfflineGroup(t *testing.T) {
	dir := newRepo(t, offlineConfig)
	checkClean(t, dir)
	for _, p := range []string{
		"ui/src/routes/(offline)/rides/+page.server.ts",
		"ui/src/routes/(offline)/+layout.server.ts",
		"ui/src/routes/(offline)/rides/[id]/+server.js",
	} {
		writeTenantFile(t, dir, p, "export {};\n")
		checkHas(t, dir, filepath.FromSlash(p)+": an (offline) route is client-rendered")
	}
}

// With the key the kit owns the service worker: a tenant's own src/service-worker.* is refused.
func TestCheckRefusesATenantWorkerWithOffline(t *testing.T) {
	dir := newRepo(t, offlineConfig)
	writeTenantFile(t, dir, "ui/src/service-worker.ts", "export {};\n")
	checkHas(t, dir, filepath.FromSlash("ui/src/service-worker.ts")+": with ui.offline the kit owns the service worker")
	// Without the key a tenant may write its own.
	plain := newRepo(t, uiConfig)
	writeTenantFile(t, plain, "ui/src/service-worker.ts", "export {};\n")
	checkClean(t, plain)
}

const offlineAbsent = "ui.offline is set when a tenant is generated; this tenant was generated without it"

// The key on a tenant generated without it: check says so.
func TestCheckRefusesOfflineWithoutTenantFiles(t *testing.T) {
	dir := newRepo(t, uiConfig)
	writeTenantFile(t, dir, ConfigFile, offlineConfig)
	checkHas(t, dir, offlineAbsent)

	gen := newRepo(t, offlineConfig)
	for _, p := range offlineTenantImports {
		full := filepath.Join(gen, filepath.FromSlash(p))
		b, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(full); err != nil {
			t.Fatal(err)
		}
		checkHas(t, gen, offlineAbsent+" (absent: "+p+")")
		writeTenantFile(t, gen, p, string(b))
	}
	checkClean(t, gen)
}

// tree hashes every file under dir by path.
func tree(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		var b []byte
		if e.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			b = []byte("link:" + target)
		} else if b, err = os.ReadFile(p); err != nil {
			return err
		}
		out[p] = sha256.Sum256(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Upgrade refuses the same case before it writes anything.
func TestUpgradeRefusesOfflineWithoutTenantFiles(t *testing.T) {
	dir := newRepo(t, uiConfig)
	writeTenantFile(t, dir, ConfigFile, offlineConfig)
	before := tree(t, dir)
	err := Upgrade(context.Background(), dir, "v1.5.0")
	if err == nil || !strings.Contains(err.Error(), offlineAbsent) {
		t.Fatalf("upgrade: %v, want %q", err, offlineAbsent)
	}
	after := tree(t, dir)
	if !maps.Equal(before, after) {
		t.Error("a refused upgrade changed the tree")
	}
}

// With the key, the UI's route needs body_limit of at least 64KB: the outbox's batch is up to 56 KB.
func TestCheckNeedsBodyLimitWithOffline(t *testing.T) {
	dir := newRepo(t, offlineConfig)
	checkClean(t, dir)
	manifest := filepath.Join(dir, ManifestFile)
	b, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	const line = "ui: {service: ui, port: 3000, body_limit: 64KB}"
	if !strings.Contains(string(b), line) {
		t.Fatalf("%s lacks %q", ManifestFile, line)
	}
	for limit, ok := range map[string]bool{"": false, ", body_limit: 32KB": false, ", body_limit: 63999": false,
		", body_limit: 64000": true, ", body_limit: 64KiB": true, ", body_limit: 1MB": true} {
		writeTenantFile(t, dir, ManifestFile, strings.Replace(string(b), line, "ui: {service: ui, port: 3000"+limit+"}", 1))
		problems, err := Check(dir)
		if err != nil {
			t.Fatal(err)
		}
		refused := slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, "routes.ui.body_limit") })
		if refused == ok {
			t.Errorf("body_limit %q: problems %v", limit, problems)
		}
	}
	// Without the key the route needs none.
	plain := newRepo(t, uiConfig)
	checkClean(t, plain)
}

// Kit v1.5.4: where the offline sample's test means that a session ended, it ends it on the server, as Sign out does.
// A cookie cleared in the browser leaves the session open, and with sessions.sliding an answer in flight sets it again.
func TestOfflineSampleEndsSessionsOnTheServer(t *testing.T) {
	for name, config := range map[string]string{
		"local":   offlineConfig,
		"sliding": offlineConfig + "sessions: {sliding: true}\n",
		"sso":     strings.Replace(offlineConfig, "identity: [local]", "identity: [sso]", 1),
	} {
		t.Run(name, func(t *testing.T) {
			spec := string(rendered(t, config)["ui/e2e/offline-items.spec.ts"])
			if strings.Contains(spec, "clearCookies(") {
				t.Error("offline-items.spec.ts ends a session by clearing the browser's cookies")
			}
			if !strings.Contains(spec, "context.request.post(url('/logout')") {
				t.Error("offline-items.spec.ts does not end the session through the sign-out route")
			}
			if n := strings.Count(spec, "await endSession(context);"); n != 7 {
				t.Errorf("offline-items.spec.ts ends a session %d times, want 7", n)
			}
		})
	}
}
