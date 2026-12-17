package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// userScreenFiles are the kit's user and role screens, their form pages and their end-to-end test, which ui:
// {user_screens: false} leaves out (spec 2026-12-09 decision 24, G23); tokenScreenFiles the access-token screen's.
var (
	userScreenPrefixes  = []string{"ui/src/routes/(app)/admin/", "ui/e2e/admin.spec.ts"}
	tokenScreenPrefixes = []string{"ui/src/routes/(app)/account/tokens/", "ui/e2e/tokens.spec.ts"}
)

// relinkPage is the Change single sign-on page, which opens in a sheet over the users screen: rendered with sso
// among identity and the user screens on (G24, OQ-23).
var relinkPage = []string{
	"ui/src/routes/(app)/admin/users/[id]/relink/+page.server.ts",
	"ui/src/routes/(app)/admin/users/[id]/relink/+page.svelte",
}

func underAny(p string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(pre string) bool { return strings.HasPrefix(p, pre) })
}

// The screen switches (decision 24): each off renders no route, no form page, no navigation entry, no drawer entry,
// no end-to-end spec and no view of the kit's verification specs for its screens; on (the default) renders them all.
// An upgrade to switches off removes the files.
func TestUIScreenSwitches(t *testing.T) {
	sso := strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1)
	for name, c := range map[string]struct {
		config        string
		users, tokens bool
	}{
		"default":          {sso, true, true},
		"explicitly on":    {sso + "ui: {user_screens: true, token_screen: true}\n", true, true},
		"user screens off": {sso + "ui: {user_screens: false}\n", false, true},
		"token screen off": {sso + "ui: {token_screen: false}\n", true, false},
		"both off":         {sso + "ui: {user_screens: false, token_screen: false}\n", false, false},
	} {
		t.Run(name, func(t *testing.T) {
			files := rendered(t, c.config)
			has := func(prefixes []string) bool {
				for p := range files {
					if underAny(p, prefixes) {
						return true
					}
				}
				return false
			}
			if got := has(userScreenPrefixes); got != c.users {
				t.Errorf("user screens rendered: %t, want %t", got, c.users)
			}
			if got := has(tokenScreenPrefixes); got != c.tokens {
				t.Errorf("token screen rendered: %t, want %t", got, c.tokens)
			}
			for _, p := range slices.Concat(adminPages[:4], passwordPages, relinkPage, []string{"ui/e2e/admin.spec.ts"}) {
				if (files[p] != nil) != c.users {
					t.Errorf("%s rendered: %t, want %t", p, files[p] != nil, c.users)
				}
			}
			for _, p := range slices.Concat(adminPages[4:8], []string{"ui/e2e/tokens.spec.ts"}) {
				if (files[p] != nil) != c.tokens {
					t.Errorf("%s rendered: %t, want %t", p, files[p] != nil, c.tokens)
				}
			}

			layout := string(files["ui/src/routes/(app)/+layout.svelte"])
			views := string(files["ui/e2e/views.ts"])
			shell := string(files["ui/e2e/shell.spec.ts"])
			for _, s := range []struct {
				what, text string
				want       bool
			}{
				{"the layout's Users entry", "href: '/admin/users'", c.users},
				{"the layout's Roles entry", "href: '/admin/roles'", c.users},
				{"the layout's Add user drawer page", "'./admin/users/new/+page.svelte'", c.users},
				{"the layout's Change single sign-on drawer page", `'./admin/users/\\[id\\]/relink/+page.svelte'`, c.users},
				{"the layout's Access tokens entry", "href: '/account/tokens'", c.tokens},
				{"the layout's New token drawer page", "'./account/tokens/new/+page.svelte'", c.tokens},
				{"views.ts's /admin/users", "title: '/admin/users'", c.users},
				{"views.ts's /admin/roles", "title: '/admin/roles'", c.users},
				{"views.ts's Change single sign-on page", "title: '/admin/users/[id]/relink'", c.users},
				{"views.ts's Unlink dialog", "title: 'the Unlink single sign-on dialog'", c.users},
				{"views.ts's /account/tokens", "title: '/account/tokens'", c.tokens},
				{"views.ts's New access token sheet", "title: 'the New access token sheet'", c.tokens},
				{"views.ts's Revoke token dialog", "title: 'the Revoke token dialog'", c.tokens},
				{"shell.spec.ts's Users and Roles", "'Users', 'Roles'", c.users},
				{"shell.spec.ts's Access tokens", "'Access tokens'", c.tokens},
			} {
				if got := strings.Contains(layout+views+shell, s.text); got != s.want {
					t.Errorf("%s: %t, want %t", s.what, got, s.want)
				}
			}
			for _, title := range []string{"/login", "/", "/account", "the More sheet", "the Change theme sheet"} {
				if !strings.Contains(views, "title: '"+title+"'") {
					t.Errorf("views.ts does not list %s", title)
				}
			}
		})
	}

	// Without the ui part the switches have nothing to switch.
	for _, key := range []string{"user_screens", "token_screen"} {
		_, err := ParseConfig([]byte(baseConfig + "ui: {" + key + ": false}\n"))
		if want := "ui." + key + " is set but parts has no ui"; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ui.%s without the ui part: err %v, want one containing %q", key, err, want)
		}
	}

	// Turning both off and upgrading removes every file of the two screens; check then passes.
	dir := newRepo(t, sso)
	before := snapshot(t, dir)
	for _, p := range slices.Concat(adminPages, passwordPages, relinkPage) {
		if _, ok := before[filepath.FromSlash(p)]; !ok {
			t.Fatalf("a default local and sso tenant lacks %s", p)
		}
	}
	cfg := filepath.Join(dir, ConfigFile)
	b, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(b, "ui: {user_screens: false, token_screen: false}\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	for p := range snapshot(t, dir) {
		if underAny(filepath.ToSlash(p), slices.Concat(userScreenPrefixes, tokenScreenPrefixes)) {
			t.Errorf("upgrade with the screens off kept %s", p)
		}
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}
}

// The users screen offers Unlink and Change single sign-on with sso among identity only: its server file has the
// unlink action and marks each user who signs in with the provider; without sso the users page renders as before.
// TestUnlinkLockOutOnlyForAnSSOAdministrator: admin.spec.ts unlinks the last administrator's single sign-on only
// where that administrator signs in through the provider. With a password source (local or ldap) person is a
// password user with no single sign-on identity, so their users row has no Unlink and the step would wait for it
// forever (cross-product [sso, ldap] UI configurations, 2026-12-11).
func TestUnlinkLockOutOnlyForAnSSOAdministrator(t *testing.T) {
	const step = "Unlink single sign-on for ${person.username}"
	for identity, want := range map[string]bool{
		"[sso]":              true,
		"[sso, ldap]":        false,
		"[local, sso]":       false,
		"[local, sso, ldap]": false,
		"[local]":            false,
		"[ldap]":             false,
	} {
		t.Run(identity, func(t *testing.T) {
			files := rendered(t, strings.Replace(uiConfig, "identity: [local]", "identity: "+identity, 1))
			if got := strings.Contains(string(files["ui/e2e/admin.spec.ts"]), step); got != want {
				t.Errorf("admin.spec.ts unlinks the last administrator: %t, want %t", got, want)
			}
		})
	}
}

func TestUsersScreenSingleSignOnActions(t *testing.T) {
	for name, config := range map[string]string{
		"local":     uiConfig,
		"local+sso": strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1),
		"sso":       strings.Replace(uiConfig, "identity: [local]", "identity: [sso]", 1),
		"ldap":      strings.Replace(uiConfig, "identity: [local]", "identity: [ldap]", 1),
	} {
		t.Run(name, func(t *testing.T) {
			files := rendered(t, config)
			sso := strings.Contains(name, "sso")
			server := string(files["ui/src/routes/(app)/admin/users/+page.server.ts"])
			page := string(files["ui/src/routes/(app)/admin/users/+page.svelte"])
			for _, s := range []struct{ file, text string }{
				{server, "unlink: async"},
				{server, "admin.unlinkIdentity("},
				{server, "sso: source === ssoIssuer"},
				{page, "onUnlink="},
				{page, "relinkHref="},
				{page, "confirmUnlink="},
			} {
				if strings.Contains(s.file, s.text) != sso {
					t.Errorf("the users page has %q: %t, want %t", s.text, !sso, sso)
				}
			}
			for _, p := range relinkPage {
				if (files[p] != nil) != sso {
					t.Errorf("%s rendered: %t, want %t", p, files[p] != nil, sso)
				}
			}
			if sso && !strings.Contains(string(files["ui/src/routes/(app)/admin/users/[id]/relink/+page.server.ts"]), "admin.relinkIdentity(") {
				t.Error("the relink page does not call RelinkIdentity")
			}
		})
	}
}

// Kit v1.5.4: where no one is added on the users screen (no local passwords, or AUTH_MODE oidc), it says where people
// come from: the directory's groups named after the tenant, and how their account appears.
func TestUsersScreenSaysWherePeopleAreAdded(t *testing.T) {
	const groups = "People are added in the directory: put them in the group reports and in the group reports-<role> of each role they need. "
	const firstSignIn = groups + "Their account appears here after their first sign-in."
	const operator = groups + "An operator then adds their account with the admin command create-external."
	existing := func(c string) string { return c + "external_accounts: existing\n" }
	for name, c := range map[string]struct {
		config, note string
	}{
		"local":         {uiConfig, ""},
		"local+ldap":    {strings.Replace(uiConfig, "identity: [local]", "identity: [local, ldap]", 1), ""},
		"local+sso":     {strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1), firstSignIn},
		"sso":           {strings.Replace(uiConfig, "identity: [local]", "identity: [sso]", 1), firstSignIn},
		"sso existing":  {existing(strings.Replace(uiConfig, "identity: [local]", "identity: [sso]", 1)), operator},
		"ldap":          {strings.Replace(uiConfig, "identity: [local]", "identity: [ldap]", 1), firstSignIn},
		"ldap existing": {existing(strings.Replace(uiConfig, "identity: [local]", "identity: [ldap]", 1)), operator},
	} {
		t.Run(name, func(t *testing.T) {
			files := rendered(t, c.config)
			page := string(files["ui/src/routes/(app)/admin/users/+page.svelte"])
			spec := string(files["ui/e2e/admin.spec.ts"])
			if c.note == "" {
				// Passwords are always offered: the screen shows Add user and never the sentence.
				if strings.Contains(page, "directoryNote") || strings.Contains(spec, "People are added in the directory:") {
					t.Error("the users page or its test has the directory sentence where Add user is always offered")
				}
				return
			}
			if !strings.Contains(page, "'"+c.note+"'") || !strings.Contains(page, "{directoryNote}") {
				t.Errorf("the users page does not pass UsersScreen the sentence %q", c.note)
			}
			// The end-to-end test asserts it where the API offers no password (no local source); with local, its
			// absence under AUTH_MODE both.
			local := strings.Contains(name, "local")
			if got := strings.Contains(spec, c.note); got == local {
				t.Errorf("admin.spec.ts asserts the sentence: %t, want %t", got, !local)
			}
		})
	}
}
