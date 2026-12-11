package scaffold

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// auditBase is a tenant with local passwords and the UI, without audit.
const auditBase = "kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\nimage: {registry: ghcr.io/example}\n" +
	"parts: [api, ui]\nstore: sqlite\nidentity: [local]\nacl: {resource_grants: false}\nservice_auth: token\nexposure: private\n"

// TestAuditHashedNeedsAPasswordSource: audit: {usernames: hashed} (spec 2026-12-09 §6.7, OQ-10) takes plain or hashed,
// and hashed needs a password source, local or ldap, since only a password sign-in writes the line it changes.
func TestAuditHashedNeedsAPasswordSource(t *testing.T) {
	sso := strings.Replace(auditBase, "identity: [local]", "identity: [sso]", 1)
	for _, c := range []struct{ config, want string }{
		{sso + "audit: {usernames: hashed}\n",
			"audit.usernames hashed needs local or ldap among identity: only a password sign-in writes the audit line it hashes"},
		{auditBase + "audit: {usernames: sha256}\n", `unknown audit.usernames "sha256"; use one of [plain hashed]`},
		{auditBase + "audit: {usernames: HASHED}\n", `unknown audit.usernames "HASHED"`},
		{auditBase + "audit: {passwords: hashed}\n", "field passwords not found"},
	} {
		if _, err := ParseConfig([]byte(c.config)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", c.config, err, c.want)
		}
	}
	for _, config := range []string{
		auditBase + "audit: {usernames: hashed}\n",
		auditBase + "audit: {usernames: plain}\n",
		auditBase + "audit: {}\n",
		strings.Replace(auditBase, "identity: [local]", "identity: [ldap]", 1) + "audit: {usernames: hashed}\n",
		strings.Replace(auditBase, "identity: [local]", "identity: [sso, ldap]", 1) + "audit: {usernames: hashed}\n",
		sso + "audit: {usernames: plain}\n",
	} {
		if _, err := ParseConfig([]byte(config)); err != nil {
			t.Errorf("%s: refused: %v", config, err)
		}
	}
	cfg, err := ParseConfig([]byte(auditBase + "audit: {usernames: hashed}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Audit.Hashed() {
		t.Error("audit.usernames hashed parsed as plain")
	}
}

// TestAuditKeyIsRenderedOnlyWhenHashed: without hashed, or with plain, no file names AUDIT_KEY and the renders are
// v1.2's; with hashed, serve requires AUDIT_KEY and hands it to the session service, the manifest generates the secret
// and passes it to the API, the generated tests and scripts give serve a key, and the smoke checks the audit line.
func TestAuditKeyIsRenderedOnlyWhenHashed(t *testing.T) {
	plain := rendered(t, auditBase)
	if !slices.Equal(digestsOf(plain), digestsOf(rendered(t, auditBase+"audit: {usernames: plain}\n"))) {
		t.Error("audit.usernames plain renders differently from no audit")
	}
	for path, b := range plain {
		// The vendored skills describe every option, identically in every tenant (TestVendoredCopiesMatchKit), as in
		// TestDirectoryIsRenderedOnlyWhenSet; the code, scripts, manifest and .agents/tenantkit.md name the key only with it.
		if strings.HasPrefix(path, ".agents/skills/") {
			continue
		}
		if strings.Contains(string(b), "AUDIT_KEY") || strings.Contains(string(b), "audit_key") || strings.Contains(string(b), "WithAuditKey") {
			t.Errorf("%s names the audit key without audit.usernames hashed", path)
		}
	}
	if s := string(plain[".agents/skills/configure-identity/SKILL.md"]); !strings.Contains(s, "AUDIT_KEY") || !strings.Contains(s, "audit_key") {
		t.Error("the configure-identity skill does not document AUDIT_KEY and audit_key for audit.usernames hashed")
	}
	hashed := rendered(t, auditBase+"audit: {usernames: hashed}\n")
	for path, wants := range map[string][]string{
		"api/cmd/reports-api/main.go": {
			"AuditKey string `env:\"AUDIT_KEY,required\"`",
			`if len(s.AuditKey) < sessionsvc.MinAuditKey {`,
			`return app.Runtime{}, fmt.Errorf("config: AUDIT_KEY must be at least %d characters", sessionsvc.MinAuditKey)`,
			`signIn = append(signIn, sessionsvc.WithAuditKey([]byte(s.AuditKey)))`,
			`signIn...)`,
		},
		"api/cmd/reports-api/main_test.go": {"func TestServeRefusesShortAuditKey(t *testing.T) {", `"AUDIT_KEY": testAuditKey, `},
		ManifestFile:                       {"  audit_key: {source: generated, kind: token, length: 48, min_length: 32}", `      AUDIT_KEY: "${secret.audit_key}"`},
		"scripts/smoke.sh":                 {`AUDIT_ENV=(-e "AUDIT_KEY=`, `"${AUDIT_ENV[@]}"`, `"username_hmac"`},
		"scripts/ui-e2e.sh":                {`AUDIT_KEY="$(random 24)" INTERNAL_API_TOKEN="$TOKEN" "$WORK/api" serve`},
	} {
		for _, want := range wants {
			if !strings.Contains(string(hashed[path]), want) {
				t.Errorf("with audit.usernames hashed, %s lacks %q", path, want)
			}
		}
	}
	// Every serve the generated tests start gets a key.
	main := string(hashed["api/cmd/reports-api/main_test.go"])
	if a, s := strings.Count(main, `"AUDIT_KEY": `), strings.Count(main, `"SERVICE_KEYS": `); a != s {
		t.Errorf("main_test.go gives AUDIT_KEY to %d serve environments and SERVICE_KEYS to %d", a, s)
	}
}

// digestsOf lists each file's path and digest, sorted.
func digestsOf(files map[string][]byte) []string {
	var out []string
	for p, b := range files {
		out = append(out, p+" "+digest(File{Path: p, Data: b}))
	}
	slices.Sort(out)
	return out
}

// TestCheckRequiresAuditKey: with audit.usernames hashed, check requires the generated audit_key secret and its passing
// to the API as AUDIT_KEY.
func TestCheckRequiresAuditKey(t *testing.T) {
	dir := newRepo(t, auditBase+"audit: {usernames: hashed}\n")
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("a new tenant: problems %v, err %v", problems, err)
	}
	path := filepath.Join(dir, ManifestFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for line := range strings.Lines(string(b)) {
		if !strings.Contains(line, "audit_key") {
			kept = append(kept, line)
		}
	}
	if err := os.WriteFile(path, []byte(strings.Join(kept, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		ManifestFile + ": part api needs secrets.audit_key.kind = token",
		ManifestFile + ": part api needs secrets.audit_key.source = generated",
		ManifestFile + ": part api needs services.api.env.AUDIT_KEY = ${secret.audit_key}",
	} {
		if !slices.Contains(problems, want) {
			t.Errorf("problems %v lack %q", problems, want)
		}
	}
	// Without hashed, check asks for neither.
	plain := newRepo(t, auditBase)
	if problems, err := Check(plain); err != nil || len(problems) > 0 {
		t.Fatalf("a tenant without audit: problems %v, err %v", problems, err)
	}
}
