package scaffold

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// directoryBase is a single sign-on tenant with the UI, without directory.
const directoryBase = "kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\nimage: {registry: ghcr.io/example}\n" +
	"parts: [api, ui]\nstore: sqlite\nidentity: [local, sso]\nacl: {resource_grants: false}\nservice_auth: token\nexposure: private\n"

// TestDirectoryRefusedWithoutDirectorySource: directory: {ldap: true} (spec 2026-12-09 §6.8, G16) re-reads roles from
// directory groups, so it needs sso or ldap among identity (OQ-11).
func TestDirectoryRefusedWithoutDirectorySource(t *testing.T) {
	local := strings.Replace(directoryBase, "identity: [local, sso]", "identity: [local]", 1)
	for _, c := range []struct{ config, want string }{
		{local + "directory: {ldap: true}\n", "directory.ldap needs sso or ldap among identity: roles are re-read from their groups"},
		{directoryBase + "directory: {ldaps: true}\n", "field ldaps not found"},
		{directoryBase + "directory: {ldap: maybe}\n", "cannot unmarshal"},
	} {
		if _, err := ParseConfig([]byte(c.config)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", c.config, err, c.want)
		}
	}
	for _, config := range []string{
		directoryBase + "directory: {ldap: true}\n",
		strings.Replace(directoryBase, "identity: [local, sso]", "identity: [sso]", 1) + "directory: {ldap: true}\n",
		strings.Replace(directoryBase, "identity: [local, sso]", "identity: [ldap]", 1) + "directory: {ldap: true}\n",
		local + "directory: {ldap: false}\n",
		local + "directory: {}\n",
	} {
		if _, err := ParseConfig([]byte(config)); err != nil {
			t.Errorf("%s: refused: %v", config, err)
		}
	}
	cfg, err := ParseConfig([]byte(directoryBase + "directory: {ldap: true}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Directory.LDAP {
		t.Error("directory.ldap: true parsed as false")
	}
}

// TestDirectoryRefusedWithMCP: an MCP principal takes its roles from its token's groups on every call, so v1.3 refuses
// directory with the mcp part (OQ-11).
func TestDirectoryRefusedWithMCP(t *testing.T) {
	config := strings.Replace(directoryBase, "parts: [api, ui]", "parts: [api, mcp]", 1) + "directory: {ldap: true}\n"
	want := "directory.ldap with the mcp part is not available in this kit version"
	if _, err := ParseConfig([]byte(config)); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want an error containing %q", err, want)
	}
	if _, err := ParseConfig([]byte(strings.Replace(config, "directory: {ldap: true}", "directory: {ldap: false}", 1))); err != nil {
		t.Fatalf("directory.ldap false with mcp: %v", err)
	}
}

// TestDirectoryIsRenderedOnlyWhenSet: without directory, or with ldap: false, a tenant renders as before. With it, serve
// builds the directory's client from the LDAP settings in every AUTH_MODE, the manifest asks for the directory, the
// tenant gets scripts/directory.sh, and the generated tests and scripts give serve a directory.
func TestDirectoryIsRenderedOnlyWhenSet(t *testing.T) {
	before := rendered(t, directoryBase)
	if !slices.Equal(digestsOf(before), digestsOf(rendered(t, directoryBase+"directory: {ldap: false}\n"))) {
		t.Error("directory.ldap false renders differently from no directory")
	}
	for path, b := range before {
		// The kit's skills describe every option; the code and scripts a tenant runs name the directory only with it.
		if strings.HasPrefix(path, ".agents/") || strings.HasSuffix(path, ".md") {
			continue
		}
		if strings.Contains(string(b), "NewDirectory") || strings.Contains(string(b), "LDAP_URL") || strings.Contains(string(b), "tenantkit-cleanup") ||
			strings.Contains(string(b), "WithRoleCheck") || strings.Contains(string(b), "UsesDirectory") ||
			strings.Contains(string(b), "WithSignInChanges") {
			t.Errorf("%s names the directory without directory.ldap", path)
		}
	}
	if _, ok := before["scripts/directory.sh"]; ok {
		t.Error("scripts/directory.sh is rendered without directory.ldap")
	}
	files := rendered(t, directoryBase+"directory: {ldap: true}\n")
	for path, wants := range map[string][]string{
		"api/cmd/reports-api/main.go": {
			`"github.com/davcs86/homelab-tenant-kit/go/identity/ldap"`,
			"var ls ldap.Settings",
			`dir, err := ldap.NewDirectory(ls, "reports", roles)`,
			// The directory serve builds is the cleanup runner's (Phase 5a Task 11, decision 26).
			`return directory.Fresh(ctx, db, dir, userID)`,
			`app.Task{Name: "tenantkit-cleanup"`,
			// Role refresh on session use and in the kit task (Phase 5a Task 12, decision 20).
			`session.NewManager(db, internal, sessionTTL, session.WithRoleCheck(roleCheck))`,
			`refresher.OnSessionUse`,
			`app.Task{Name: "tenantkit-directory"`,
			// A role change found at sign-in (the gap-fill after Task 12, decision 20).
			`sessionsvc.WithSignInChanges(directory.SignIn)`,
			// The admin CLI's directory verbs (Phase 5a Task 13, §6.8): refused without the directory's settings.
			`UsesDirectory: true, Tenant: "reports"`,
			`Issuer: cfg.OIDCIssuer}`,
			`env.Directory = &directory.Refresher{`,
		},
		"api/cmd/reports-api/main_test.go": {"func TestServeBuildsTheDirectoryUnderOIDC(t *testing.T) {", "func ldapEnv(k string) string {",
			"func TestServeRefusesADirectoryOutsideTheTransportRule(t *testing.T) {",
			"func TestAdminRefusesDirectoryVerbsWithoutTheDirectory(t *testing.T) {"},
		"scripts/directory.sh": {"directory.sh start <dir> <tenant>"},
		"scripts/smoke.sh":     {`directory start reports`, `"${LDAP_ENV[@]}"`},
		"scripts/ui-e2e.sh":    {`bash "$DIRECTORY_SH" start "$DIRECTORY" reports`},
	} {
		for _, want := range wants {
			if !strings.Contains(string(files[path]), want) {
				t.Errorf("with directory.ldap, %s lacks %q", path, want)
			}
		}
	}
	main := string(files["api/cmd/reports-api/main.go"])
	if strings.Contains(main, "ldap.New(ls") || strings.Contains(main, "sessionsvc.WithLDAP(sessionsvc.LDAP{") {
		t.Error("directory.ldap alone gives the tenant password sign-in through the directory")
	}
	// The directory's settings are read whatever AUTH_MODE is: not inside the AUTH_MODE checks.
	if i, j := strings.Index(main, "var ls ldap.Settings"), strings.Index(main, "if cfg.AuthMode != sessionsvc.AuthModeLocal {"); i < 0 || j < 0 || i > j {
		t.Error("main.go does not read the directory's settings before the AUTH_MODE checks")
	}
	if schemaHasLDAP() && !strings.Contains(string(files[ManifestFile]), "\nldap: true\n") {
		t.Error("with directory.ldap, the manifest does not ask for the directory")
	}
	// With the ldap source too, serve reads the settings once and builds both.
	both := string(rendered(t, strings.Replace(directoryBase, "identity: [local, sso]", "identity: [ldap, sso]", 1)+
		"directory: {ldap: true}\n")["api/cmd/reports-api/main.go"])
	if strings.Count(both, "config.Load(getenv, &ls)") != 1 || !strings.Contains(both, "sessionsvc.WithLDAP(sessionsvc.LDAP{") ||
		!strings.Contains(both, "ldap.NewDirectory(ls") {
		t.Error("with the ldap source and directory.ldap, main.go does not read the settings once for both")
	}
}

// TestCheckRequiresLDAPWithDirectory: with directory.ldap, check requires the manifest's ldap: true, which gives the API
// its account in the directory, as it does for the ldap source.
func TestCheckRequiresLDAPWithDirectory(t *testing.T) {
	if !schemaHasLDAP() {
		t.Skip("the vendored platform schema defines no ldap")
	}
	dir := newRepo(t, strings.Replace(directoryBase, "parts: [api, ui]", "parts: [api]", 1)+"directory: {ldap: true}\n")
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("a new tenant: problems %v, err %v", problems, err)
	}
	path := filepath.Join(dir, ManifestFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), "\nldap: true\n", "\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := Check(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := ManifestFile + ": part api needs ldap = true"; !slices.Contains(problems, want) {
		t.Errorf("problems %v lack %q", problems, want)
	}
}

// TestImportPreFlightRenderedWithDirectoryOnly: with directory.ldap and a SQLite store, serve's import runs the
// directory pre-flight before the marker and migrate accepts --import-check --directory (spec 2026-12-09 §6.3, §7.2,
// OQ-21), with its generated test; without directory, or with postgres (no import), main.go has none of it.
func TestImportPreFlightRenderedWithDirectoryOnly(t *testing.T) {
	wants := []string{"importer.PreFlightDirectory(getenv, required,", "imp.Directory = dir",
		`withDirectory := slices.Equal(args, []string{"--import-check", app.MigrateDirectoryFlag})`}
	for name, c := range map[string]struct {
		config string
		want   bool
	}{
		"directory, sqlite":   {directoryBase + "directory: {ldap: true}\n", true},
		"no directory":        {directoryBase, false},
		"directory, postgres": {strings.Replace(directoryBase, "store: sqlite", "store: postgres", 1) + "directory: {ldap: true}\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			files := rendered(t, c.config)
			main := string(files["api/cmd/reports-api/main.go"])
			for _, w := range wants {
				if strings.Contains(main, w) != c.want {
					t.Errorf("main.go has %q: %t, want %t", w, !c.want, c.want)
				}
			}
			if got := strings.Contains(string(files["api/cmd/reports-api/main_test.go"]), "func TestImportCheckDirectoryFlag(t *testing.T) {"); got != c.want {
				t.Errorf("main_test.go has TestImportCheckDirectoryFlag: %t, want %t", got, c.want)
			}
		})
	}
}
