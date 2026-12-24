package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// uiSlots are the tenant-owned UI slots kit v1.4 adds (spec 2026-12-09 G23, Phase 6 Task A8): the shell around the
// signed-in pages, the account page's tenant sections and the tenant's server hook.
var uiSlots = []string{"ui/src/lib/slots/Layout.svelte", "ui/src/lib/slots/account.ts", "ui/src/lib/slots/handle.ts"}

// The slots (G23): every UI tenant gets the three tenant-owned defaults, which draw the kit's shell, add no account
// section and pass every request on, and the kit-owned files reach the app through them: the layout draws Layout
// with the kit's navigation and the user, the account page draws and loads each section after the kit's, and the
// tenant handle runs after the session is read and before an anonymous visitor is sent to /login. Without the ui
// part there are none.
func TestUISlots(t *testing.T) {
	for _, identity := range []string{"[local]", "[local, sso]", "[sso]", "[ldap]"} {
		t.Run(identity, func(t *testing.T) {
			cfg, err := ParseConfig([]byte(strings.Replace(uiConfig, "identity: [local]", "identity: "+identity, 1)))
			if err != nil {
				t.Fatal(err)
			}
			all, err := Render(cfg)
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{}
			for _, f := range all {
				files[f.Path] = string(f.Data)
				if slices.Contains(uiSlots, f.Path) && f.Owner != Tenant {
					t.Errorf("%s is kit-owned; a slot is the tenant's", f.Path)
				}
			}
			for _, p := range uiSlots {
				if _, ok := files[p]; !ok {
					t.Errorf("%s is not rendered", p)
				}
			}
			hooks := files["ui/src/hooks.server.ts"]
			layout := files["ui/src/routes/(app)/+layout.svelte"]
			page := files["ui/src/routes/(app)/account/+page.svelte"]
			server := files["ui/src/routes/(app)/account/+page.server.ts"]
			for _, c := range []struct{ file, name, text string }{
				{hooks, "hooks.server.ts", "import { handle as tenantHandle } from './lib/slots/handle.js';"},
				{hooks, "hooks.server.ts", "sequence(originGuard(env.origin), sessionHandle(api), tenantHandle, signedIn, theme)"},
				{layout, "+layout.svelte", "import Layout from '../../lib/slots/Layout.svelte';"},
				{layout, "+layout.svelte", "<Layout {appName} {entries}"},
				{layout, "+layout.svelte", " user={data.user}>"},
				{page, "account/+page.svelte", "import { sections as tenantSections } from '../../../lib/slots/account.js';"},
				{page, "account/+page.svelte", "{#each shown.filter((s) => s.column === column) as section (section.id)}"},
				{page, "account/+page.svelte", "<section.component data={data.sections[section.id]} form={sectionForm(form, section.id)} />"},
				{server, "account/+page.server.ts", "import { sections as tenantSections } from '../../../lib/slots/account.js';"},
				{server, "account/+page.server.ts", "s.load?.(event, api)"},
				{server, "account/+page.server.ts", "sections: await sectionData(event)"},
				{files["ui/src/lib/slots/Layout.svelte"], "Layout.svelte", "<AppShell appName={productName} {entries} {drawer}>"},
				{files["ui/src/lib/slots/account.ts"], "account.ts", "import { devicesSection } from '../devices-section.js';"},
				{files["ui/src/lib/slots/account.ts"], "account.ts", "export const sections: AccountSection[] = [devicesSection];"},
				{files["ui/src/lib/slots/handle.ts"], "handle.ts", "export const handle: Handle = ({ event, resolve }) => resolve(event);"},
			} {
				if !strings.Contains(c.file, c.text) {
					t.Errorf("%s lacks %q", c.name, c.text)
				}
			}
			if strings.Contains(layout, "<AppShell") {
				t.Error("+layout.svelte draws AppShell itself; the Layout slot draws the shell")
			}
			if strings.Contains(hooks, "PUBLIC_UNDER") {
				t.Error("hooks.server.ts has public patterns without ui.public_paths")
			}
		})
	}
	for p := range rendered(t, baseConfig) {
		if strings.HasPrefix(p, "ui/") {
			t.Errorf("an API-only tenant renders %s", p)
		}
	}
}

// NavEntry's permission (KIT-25): both layouts leave out an entry of nav.ts whose permission the person does not hold
// before they hand the entries to the Layout slot, (app) by the server's answer, (offline) by the identity on the device.
func TestLayoutsLeaveOutEntriesWithoutPermission(t *testing.T) {
	const own = "const own: NavEntry[] = nav;"
	for _, identity := range []string{"[local]", "[local, sso]", "[ldap]"} {
		for _, offline := range []string{"", "ui: {offline: true}\n"} {
			files := rendered(t, strings.Replace(uiConfig, "identity: [local]", "identity: "+identity, 1)+offline)
			for _, c := range []struct{ file, text string }{
				{"ui/src/routes/(app)/+layout.server.ts", "permissions: user.permissions,"},
				{"ui/src/routes/(app)/+layout.svelte", own},
				{"ui/src/routes/(app)/+layout.svelte",
					"...own.filter((e) => e.permission === undefined || data.permissions.includes(e.permission))"},
				{"ui/src/routes/(offline)/+layout.svelte", own},
				{"ui/src/routes/(offline)/+layout.svelte", "permissions = o.identity.permissions;"},
				{"ui/src/routes/(offline)/+layout.svelte",
					"...own.filter((e) => e.permission === undefined || permissions.includes(e.permission))"},
			} {
				if strings.Contains(c.file, "(offline)") && offline == "" {
					continue
				}
				if !strings.Contains(string(files[c.file]), c.text) {
					t.Errorf("identity %s, %q: %s lacks %q", identity, offline, c.file, c.text)
				}
			}
			// The app's own entries stand before the kit's.
			for _, file := range []string{"ui/src/routes/(app)/+layout.svelte", "ui/src/routes/(offline)/+layout.svelte"} {
				if layout, ok := files[file]; ok &&
					strings.Index(string(layout), "...own.filter(") > strings.Index(string(layout), "href: '/account',") {
					t.Errorf("identity %s, %q: %s puts the kit's entries first", identity, offline, file)
				}
			}
		}
	}
}

// ui.public_paths (G23, OQ-14): exact paths and patterns ending in /*, which join the paths an anonymous visitor
// reaches; / and /* are refused, as are a path that is not one, a repeat and the key without the ui part.
func TestUIPublicPaths(t *testing.T) {
	for _, c := range []struct{ paths, want string }{
		{"['/']", `ui.public_paths "/" `},
		{"['/*']", `ui.public_paths "/*" `},
		{"['theme']", `ui.public_paths "theme" `},
		{"['/theme/']", `ui.public_paths "/theme/" `},
		{"['/in*']", `ui.public_paths "/in*" `},
		{"['/a/*/b']", `ui.public_paths "/a/*/b" `},
		{"['/a//b']", `ui.public_paths "/a//b" `},
		{"[\"/it's\"]", `ui.public_paths "/it's" `},
		{"['/a/../login']", `ui.public_paths "/a/../login" `},
		{"['/theme', '/theme']", `ui.public_paths "/theme" is listed twice`},
	} {
		_, err := ParseConfig([]byte(uiConfig + "ui: {public_paths: " + c.paths + "}\n"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("public_paths %s: err %v, want one containing %q", c.paths, err, c.want)
		}
	}
	if _, err := ParseConfig([]byte(baseConfig + "ui: {public_paths: ['/theme']}\n")); err == nil ||
		!strings.Contains(err.Error(), "ui.public_paths is set but parts has no ui") {
		t.Errorf("public_paths without the ui part: %v", err)
	}

	files := rendered(t, uiConfig+"ui: {public_paths: ['/theme', '/invite/*', '/reset/*', '/healthz/reminders']}\n")
	hooks := string(files["ui/src/hooks.server.ts"])
	for _, text := range []string{
		"\t'/theme',\n\t'/healthz/reminders'\n]);",
		"const PUBLIC_UNDER = ['/invite/', '/reset/'];",
		"!(PUBLIC.has(path) || PUBLIC_UNDER.some((under) => path.startsWith(under)))",
	} {
		if !strings.Contains(hooks, text) {
			t.Errorf("hooks.server.ts lacks %q:\n%s", text, hooks)
		}
	}
	auth := string(files["ui/e2e/auth.spec.ts"])
	for _, text := range []string{
		"test('ui.public_paths admit an anonymous visitor there and nowhere else'",
		"const admitted = ['/theme', '/healthz/reminders', '/invite/e2e-public', '/reset/e2e-public'];",
		"const refused = ['/theme/e2e', '/healthz/reminders/e2e', '/invite', '/invite-e2e', '/reset', '/reset-e2e'];",
	} {
		if !strings.Contains(auth, text) {
			t.Errorf("auth.spec.ts lacks %q", text)
		}
	}
	// A pattern's own path that another entry lists is admitted, so it is not probed as refused.
	files = rendered(t, uiConfig+"ui: {public_paths: ['/invite', '/invite/*']}\n")
	auth = string(files["ui/e2e/auth.spec.ts"])
	if want := "const refused = ['/invite-e2e'];"; !strings.Contains(auth, want) {
		t.Errorf("auth.spec.ts lacks %q", want)
	}
	if strings.Contains(string(rendered(t, uiConfig)["ui/e2e/auth.spec.ts"]), "ui.public_paths") {
		t.Error("auth.spec.ts tests public paths without ui.public_paths")
	}
}

// admin_cli.unlink false (§8.3 :792-793): the generated serve hands the admin CLI UnlinkOff with the tenant's name, so
// `admin unlink` refuses; unset or true renders main.go as before.
func TestAdminCLIUnlinkSwitch(t *testing.T) {
	main := "api/cmd/reports-api/main.go"
	directory := strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1) + "directory: {ldap: true}\n"
	for name, c := range map[string]struct {
		config string
		off    bool
	}{
		"unset":            {baseConfig, false},
		"true":             {baseConfig + "admin_cli: {unlink: true}\n", false},
		"false":            {baseConfig + "admin_cli: {unlink: false}\n", true},
		"directory, unset": {directory, false},
		"directory, false": {directory + "admin_cli: {unlink: false}\n", true},
		"empty":            {baseConfig + "admin_cli: {}\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			src := string(rendered(t, c.config)[main])
			if got := strings.Contains(src, "UnlinkOff: true"); got != c.off {
				t.Errorf("main.go turns unlink off: %t, want %t", got, c.off)
			}
			if c.off && !strings.Contains(src, `Tenant: "reports"`) {
				t.Error("main.go does not name the tenant to the admin CLI")
			}
		})
	}
	if string(rendered(t, baseConfig)[main]) != string(rendered(t, baseConfig+"admin_cli: {unlink: true}\n")[main]) {
		t.Error("admin_cli.unlink true changes main.go")
	}
}

// TestUpgradeAddsUISlotsOnce: a UI tenant from before v1.4.0 gains the three slots, the bytes a new tenant gets; an
// edit the tenant then makes survives the next upgrade, and an API-only tenant gains none.
func TestUpgradeAddsUISlotsOnce(t *testing.T) {
	dir := newRepo(t, strings.Replace(uiConfig, "kit: v0.0.0", "kit: v1.3.5", 1))
	for _, p := range uiSlots {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Fatal(err)
		}
	}
	if err := Upgrade(context.Background(), dir, "v1.4.0"); err != nil {
		t.Fatal(err)
	}
	fresh := newRepo(t, uiConfig)
	for _, p := range uiSlots {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			t.Fatalf("upgrade from v1.3.5 did not add %s: %v", p, err)
		}
		want, err := os.ReadFile(filepath.Join(fresh, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("the added %s differs from a new tenant's:\n%s", p, got)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), append(got, "\n// the tenant's edit\n"...), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Upgrade(context.Background(), dir, "v1.4.1"); err != nil {
		t.Fatal(err)
	}
	for _, p := range uiSlots {
		if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))); err != nil || !strings.HasSuffix(string(b), "// the tenant's edit\n") {
			t.Errorf("a second upgrade rewrote %s: %v", p, err)
		}
	}
	api := tenantAt(t, "v1.3.5", nil)
	if err := Upgrade(context.Background(), api, "v1.4.0"); err != nil {
		t.Fatal(err)
	}
	for _, p := range uiSlots {
		if exists(t, api, p) {
			t.Errorf("upgrading an API-only tenant added %s", p)
		}
	}
}
