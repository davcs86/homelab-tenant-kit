package scaffold

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
)

// confinedRoles is `admin roles` for happybabytracker's role set (kit v1.4.2, Phase 6 Task B9): no role manages
// users, and admin, the first role without, is the one the tenant confines to its own admin area.
const confinedRoles = "admin parent:read,parent:manage,invite:issue\ncaregiver kid:read,entry:read\nguardian kid:read,kid:update\nparent kid:create,profile:read"

// TestUIE2ERole (kit v1.4.2, Phase 6 Task B9): tenantkit.yaml's ui.e2e_role names the role without user
// administration scripts/ui-e2e.sh gives the people its tests sign in (E2E_MEMBER_ROLE), and the person too when no
// role manages users (E2E_PERSON_ROLE), so a tenant can confine the first such role to an area of its own. A role
// that manages users still makes the person an administrator. Unset, the first role without user administration is
// used, as before; a named role that roles.yaml lacks, or that manages users, stops the script before serve.
func TestUIE2ERole(t *testing.T) {
	roles := func(t *testing.T, config string, env ...string) (map[string]string, string, error) {
		t.Helper()
		out := filepath.Join(t.TempDir(), "env")
		stdout, stderr, _, err := runE2E(t, config, append(env, "ENV_OUT="+out)...)
		b, _ := os.ReadFile(out)
		got := map[string]string{}
		for line := range strings.SplitSeq(string(b), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok && strings.HasSuffix(k, "_ROLE") {
				got[k] = v
			}
		}
		return got, stdout + stderr, err
	}
	sso := strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1)
	for _, c := range []struct {
		name, config, roles string
		person, member      string
	}{
		{"unset, no role manages users", sso, confinedRoles, "admin", "admin"},
		{"unset, the generated role set", sso, "", "admin", "member"},
		{"parent, no role manages users", sso + "ui: {e2e_role: parent}\n", confinedRoles, "parent", "parent"},
		{"local only", uiConfig + "ui: {e2e_role: parent}\n", confinedRoles, "parent", "parent"},
		{"a role manages users", sso + "ui: {e2e_role: reader}\n",
			"admin item:read,tenantkit_users:read,tenantkit_users:manage\nmember item:read\nreader item:read", "admin", "reader"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, printed, err := roles(t, c.config, "ADMIN_ROLES="+c.roles)
			if err != nil {
				t.Fatalf("ui-e2e: %v\n%s", err, printed)
			}
			if got["E2E_PERSON_ROLE"] != c.person || got["E2E_MEMBER_ROLE"] != c.member {
				t.Errorf("person %q and member %q, want %q and %q", got["E2E_PERSON_ROLE"], got["E2E_MEMBER_ROLE"], c.person, c.member)
			}
		})
	}
	for _, c := range []struct{ name, roles string }{
		{"a role roles.yaml lacks", "admin item:read\nmember item:read"},
		{"a role that manages users", "admin item:read\nparent item:read,tenantkit_users:manage"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, printed, err := roles(t, sso+"ui: {e2e_role: parent}\n", "ADMIN_ROLES="+c.roles)
			if err == nil || len(got) != 0 || !strings.Contains(printed, "ui.e2e_role parent is not a role of api/acl/roles.yaml without tenantkit_users:manage") {
				t.Errorf("err %v, serve started %t, printed:\n%s\nwant a stop before serve that names ui.e2e_role", err, len(got) != 0, printed)
			}
		})
	}

	// The key needs the ui part and a name acl accepts for a role.
	if _, err := ParseConfig([]byte(baseConfig + "ui: {e2e_role: parent}\n")); err == nil ||
		!strings.Contains(err.Error(), "ui.e2e_role is set but parts has no ui") {
		t.Errorf("e2e_role without the ui part: %v", err)
	}
	for _, name := range []string{"parent", "p", "care_giver", "role.v2", "a-" + strings.Repeat("b", 62), "Parent", "9th",
		"-x", "a b", "a'b", "a" + strings.Repeat("b", 64)} {
		_, cfgErr := ParseConfig([]byte(uiConfig + "ui: {e2e_role: \"" + name + "\"}\n"))
		_, aclErr := acl.LoadRoles(fstest.MapFS{"roles.yaml": {Data: []byte("roles:\n  \"" + name + "\": [item:read]\n")}}, "roles.yaml")
		if (cfgErr == nil) != (aclErr == nil) {
			t.Errorf("role %q: tenantkit.yaml says %v, roles.yaml %v", name, cfgErr, aclErr)
		}
		if cfgErr != nil && !strings.Contains(cfgErr.Error(), "ui.e2e_role") {
			t.Errorf("role %q: %v does not name ui.e2e_role", name, cfgErr)
		}
	}
}
