package scaffold

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	accountSlot     = "ui/src/lib/slots/account.ts"
	accountSections = "ui/src/lib/account-sections.ts"
	accountServer   = "ui/src/routes/(app)/account/+page.server.ts"
	accountPage     = "ui/src/routes/(app)/account/+page.svelte"
)

// TestAccountSectionsAPI (kit v1.4.2, owner decision 2026-12-16): every UI tenant renders the kit-owned
// lib/account-sections.ts (the AccountSection type with actions and visible, and the helpers the account page runs),
// whose actions are named <id>.<name> beside the password card's, which is default until a section has actions and
// password then (SvelteKit allows no default beside named actions); the load and the page draw only the sections the
// person sees, and each section gets form only for its own answer. The password card's answers keep saved and message
// and add section: 'password'. A new tenant's account.ts takes the type from the kit's module.
func TestAccountSectionsAPI(t *testing.T) {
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
			has(accountSections, "(event: RequestEvent, api: Clients, httpError: (err: unknown) => HttpError) => unknown",
				"visible?: (user: AccountSectionUser) => boolean;",
				"if (Object.keys(named).length === 0) return password ? { default: password } : {};",
				"return password ? { password, ...named } : named;",
				"named[`${section.id}.${name}`]", "error(404, 'Not Found')", "section: section.id")
			has(accountServer, "const sections: AccountSection[] = tenantSections;",
				"const visible = shown(sections, await event.locals.user);",
				"export const actions: Actions = accountActions(\n\tsections,\n")
			has(accountPage, "const shown = $derived(sections.filter((s) => s.id in data.sections));",
				"form={sectionForm(form, section.id)}")
			has(accountSlot, "import type { AccountSection } from '../account-sections.js';",
				"import { devicesSection } from '../devices-section.js';",
				"export const sections: AccountSection[] = [devicesSection];")
			if strings.HasPrefix(name, "local") {
				has(accountServer, "return { saved: true, section: 'password' };", "section: 'password' });")
				has(accountPage, "const passwordAction = namedActions(sections) ? '?/password' : undefined;",
					"await postAction<", "`/account${passwordAction ?? ''}`,", "passwordForm(form)?.saved === true",
					"passwordForm(form)?.message", "action={passwordAction}")
			}
		})
	}
}

// TestUpgradeKeepsAccountSections: a v1.4.1 tenant's own account.ts, with sections of the type it declares itself
// (no actions, no visible), is never rewritten by the upgrade to v1.4.2, and the kit's new account page and its server
// still take only sections from it, as a list of the kit's AccountSection, whose new fields are optional: such a tenant
// keeps working unchanged (kit CI's api-ui-local-sso-v14 overlay runs one end to end).
func TestUpgradeKeepsAccountSections(t *testing.T) {
	const own = `import type { ServerLoadEvent } from '@sveltejs/kit';
import type { Component } from 'svelte';
import type { Clients } from '@hom3lab/tenant-kit-server';
import Mine from './Mine.svelte';

export type AccountSection = {
	id: string;
	title: string;
	component: Component<{ data: any }>;
	load?: (event: ServerLoadEvent, api: Clients) => unknown;
};

export const sections: AccountSection[] = [{ id: 'mine', title: 'Mine', component: Mine }];
`
	dir := newRepo(t, strings.Replace(uiConfig, "kit: v0.0.0", "kit: v1.4.1", 1))
	for _, p := range []string{tenantWorkflow, userCreatedHook} {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, filepath.FromSlash(accountSlot))
	if err := os.WriteFile(path, []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v1.4.2"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != own {
		t.Fatalf("the upgrade rewrote the tenant's account.ts: %v\n%s", err, got)
	}
	for _, p := range []string{accountServer, accountPage} {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			t.Fatal(err)
		}
		src := string(b)
		if !strings.Contains(src, "import { sections as tenantSections } from '../../../lib/slots/account.js';") ||
			!strings.Contains(src, "const sections: AccountSection[] = tenantSections;") ||
			strings.Count(src, "lib/slots/account.js") != 1 {
			t.Errorf("%s takes more than sections from account.ts, or not as the kit's AccountSection", p)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(accountSections))); err != nil {
		t.Errorf("the upgrade did not write %s: %v", accountSections, err)
	}
}
