package scaffold

import (
	"regexp"
	"strings"
	"testing"
)

// TestUIProductName (kit v1.9.0, owner, 2026-12-24): ui.product_name is the name people read on the kit's screens, in
// its pages' titles and in a new tenant's own files; unset, they show the tenant's name, as before. The session
// cookie, the sign-in flow and what the app keeps on a device carry the tenant's name either way.
func TestUIProductName(t *testing.T) {
	offline := strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1) + "ui: {offline: true"
	for _, c := range []struct{ name, config, ts, html string }{
		{"unset", offline + "}\n", `'reports'`, "reports"},
		{"set", offline + ", product_name: Happy reports}\n", `'Happy reports'`, "Happy reports"},
		{"escaped", offline + ", product_name: \"Ana's <b> & Co\"}\n", `'Ana\'s \u003Cb\u003E \u0026 Co'`, "Ana&#39;s &lt;b&gt; &amp; Co"},
	} {
		t.Run(c.name, func(t *testing.T) {
			files := rendered(t, c.config)
			has := func(path, text string) {
				t.Helper()
				if !strings.Contains(string(files[path]), text) {
					t.Errorf("%s lacks %q", path, text)
				}
			}
			has("ui/src/lib/app.ts", "export const appName = 'reports';")
			has("ui/src/lib/app.ts", "export const productName = "+c.ts+";")
			has("ui/src/lib/offline/app.ts", "export const displayName = "+c.ts+";")
			has("ui/src/lib/offline/app.ts", "export const shortName = "+c.ts+";")
			has("ui/src/error.html", "<title>This page can’t be shown · "+c.html+"</title>")
			has("ui/src/lib/slots/Layout.svelte", "<AppShell appName={productName} ")
			title := regexp.MustCompile(`(<title>|documentTitle=").*\{appName\}|<(ErrorScreen|LoginScreen)\s+\{appName\}`)
			for path, b := range files {
				if m := title.Find(b); strings.HasSuffix(path, ".svelte") && m != nil {
					t.Errorf("%s shows the tenant's name: %s", path, m)
				}
			}
			for _, path := range []string{"ui/src/lib/server/api.ts", "ui/src/routes/login/+page.server.ts", "ui/src/lib/offline/client.ts", "ui/src/lib/offline/entries.ts"} {
				has(path, "appName")
				if strings.Contains(string(files[path]), "productName") {
					t.Errorf("%s names what it stores by ui.product_name", path)
				}
			}
		})
	}
	t.Run("refused", func(t *testing.T) {
		for name, config := range map[string]string{
			"no ui part":  baseConfig + "ui: {product_name: Happy reports}\n",
			"two lines":   uiConfig + "ui: {product_name: \"Happy\\nreports\"}\n",
			"outer space": uiConfig + "ui: {product_name: \" Happy reports\"}\n",
		} {
			if _, err := ParseConfig([]byte(config)); err == nil || !strings.Contains(err.Error(), "ui.product_name") {
				t.Errorf("%s: %v, want a refusal that names ui.product_name", name, err)
			}
		}
	})
}
