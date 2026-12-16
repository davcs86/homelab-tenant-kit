package scaffold

import (
	"strings"
	"testing"
)

// TestSSOCallbackSendsATenantPurposeBackToItsPage (spec 2026-12-09 G26, Phase 6 Task A7): the kit-owned callback route
// sends a tenant purpose's refusal back to the tenant's own page, with the reason the flow added to it, and a sign-in or
// a link where it did before. A success already goes to the flow's return path. A tenant without single sign-on has no
// callback route.
func TestSSOCallbackSendsATenantPurposeBackToItsPage(t *testing.T) {
	const path = "ui/src/routes/auth/callback/+server.ts"
	for name, config := range ssoConfigs {
		t.Run(name, func(t *testing.T) {
			route := string(rendered(t, config)[path])
			ok := strings.Index(route, "if (outcome.ok) redirect(303, outcome.purpose === 'link' ? '/account?sso=linked' : outcome.to);")
			tenant := strings.Index(route, "if (outcome.to) redirect(303, outcome.to);")
			fallback := strings.Index(route, "redirect(303, `${outcome.purpose === 'link' ? '/account' : '/login'}?sso=${outcome.reason}`);")
			if ok < 0 || tenant < 0 || fallback < 0 || !(ok < tenant && tenant < fallback) {
				t.Fatalf("%s does not send a success to its return path, then a tenant purpose's refusal to its page, then the rest to /login or /account:\n%s", path, route)
			}
		})
	}
	if _, ok := rendered(t, uiConfig)[path]; ok {
		t.Errorf("a tenant without single sign-on renders %s", path)
	}
}
