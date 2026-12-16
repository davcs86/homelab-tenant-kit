package scaffold

import (
	"context"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// preChangeHook is the tenant-owned pre-change hook v1.4.0 adds (spec 2026-12-09 §6.9, G19; Phase 6 Task A6).
const preChangeHook = "api/internal/hooks/prechange.go"

// TestPreChangeHookTemplate: every covering configuration renders the tenant-owned no-op pre-change hook, gofmt-clean,
// and a main.go, gofmt-clean, that hands it to the admin RPCs and to every admin CLI environment it builds, beside the
// role-loss hook.
func TestPreChangeHookTemplate(t *testing.T) {
	for name, b := range coveringSet(t) {
		t.Run(name, func(t *testing.T) {
			cfg, err := ParseConfig(b)
			if err != nil {
				t.Fatal(err)
			}
			files, err := Render(cfg)
			if err != nil {
				t.Fatal(err)
			}
			var hook, main string
			for _, f := range files {
				switch {
				case f.Path == preChangeHook:
					if f.Owner != Tenant {
						t.Errorf("%s is kit-owned; the hook is the tenant's", f.Path)
					}
					hook = string(f.Data)
				case f.Path == "api/cmd/"+cfg.Name+"-api/main.go":
					main = string(f.Data)
				}
			}
			for _, want := range []string{"package hooks\n", `"` + KitModule + `/acl"`,
				"func PreChange(ctx context.Context, tx *sql.Tx, c acl.Change) error {\n\treturn nil\n}\n"} {
				if !strings.Contains(hook, want) {
					t.Errorf("%s lacks %q:\n%s", preChangeHook, want, hook)
				}
			}
			for file, src := range map[string]string{preChangeHook: hook, "main.go": main} {
				if out, err := format.Source([]byte(src)); err != nil || string(out) != src {
					t.Errorf("%s is not gofmt-clean: %v", file, err)
				}
			}
			if !strings.Contains(main, "adminsvc.WithRoleLossHook(hooks.RoleLoss),\n\t\tadminsvc.WithPreChangeHook(hooks.PreChange)") {
				t.Error("main.go does not hand the pre-change hook to the admin RPCs")
			}
			envs, hooked := strings.Count(main, "RoleLoss: hooks.RoleLoss"), strings.Count(main, "RoleLoss: hooks.RoleLoss, PreChange: hooks.PreChange")
			if envs == 0 || hooked != envs {
				t.Errorf("main.go hands the pre-change hook to %d of %d admin CLI environments", hooked, envs)
			}
		})
	}
}

// TestUpgradeAddsPreChangeHookOnce: a tenant from before v1.4.0 gains the no-op pre-change hook, the bytes a new tenant
// gets; an edit the tenant then makes survives the next upgrade, a hook the tenant already holds is never rewritten,
// and a v1.4.0 tenant that removed it does not get it back.
func TestUpgradeAddsPreChangeHookOnce(t *testing.T) {
	want, err := os.ReadFile(filepath.Join(newRepo(t, baseConfig), filepath.FromSlash(preChangeHook)))
	if err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"v1.0.0", "v1.1.0", "v1.2.0", "v1.3.5"} {
		t.Run(from, func(t *testing.T) {
			moves := map[string]string{preChangeHook: ""}
			if from == "v1.0.0" {
				for _, p := range v110TenantFiles {
					moves[p] = ""
				}
			}
			if from != "v1.3.5" {
				moves[roleLossHook] = ""
			}
			dir := tenantAt(t, from, moves)
			if err := Upgrade(context.Background(), dir, "v1.4.0"); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(preChangeHook)))
			if err != nil {
				t.Fatalf("upgrade from %s did not add the hook: %v", from, err)
			}
			if string(got) != string(want) {
				t.Fatalf("the added hook differs from a new tenant's:\n%s", got)
			}
			edited := append(got, []byte("\n// the tenant's edit\n")...)
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(preChangeHook)), edited, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Upgrade(context.Background(), dir, "v1.4.1"); err != nil {
				t.Fatal(err)
			}
			if again, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(preChangeHook))); err != nil || string(again) != string(edited) {
				t.Fatalf("a second upgrade rewrote the hook: %v\n%s", err, again)
			}
		})
	}
	// A hook the v1.3.5 tenant already holds at that path is kept.
	const own = "package hooks\n\n// PreChange is the tenant's own.\nfunc PreChange() {}\n"
	dir := tenantAt(t, "v1.3.5", nil)
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(preChangeHook)), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v1.4.0"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(preChangeHook))); err != nil || string(got) != own {
		t.Fatalf("upgrade rewrote the tenant's hook: %v\n%s", err, got)
	}
	// A v1.4.0 tenant that removed the hook does not get it back.
	dir = tenantAt(t, "v1.4.0", map[string]string{preChangeHook: ""})
	if err := Upgrade(context.Background(), dir, "v1.4.1"); err != nil {
		t.Fatal(err)
	}
	if exists(t, dir, preChangeHook) {
		t.Fatal("upgrade from v1.4.0 re-created the hook the tenant removed")
	}
}

// TestOneRolePerResourceRenders: acl.one_role_per_resource has the generated migrations run the kit's stream
// kit_one_role_per_resource after the kit's own and before the tenant's (spec 2026-12-09 §6.9); unset, migrations.go
// is the bytes it was, and the option changes no other file.
func TestOneRolePerResourceRenders(t *testing.T) {
	const migrations = "api/internal/store/migrations/migrations.go"
	off := rendered(t, baseConfig)
	on := rendered(t, strings.Replace(baseConfig, "acl: {resource_grants: false}", "acl: {resource_grants: false, one_role_per_resource: true}", 1))
	if strings.Contains(string(off[migrations]), "OneRolePerResource") {
		t.Fatalf("without the option migrations.go runs the stream:\n%s", off[migrations])
	}
	src := string(on[migrations])
	for _, want := range []string{"oneRole, err := kit.OneRolePerResource(db.Dialect())",
		"migrate.Run(ctx, db, kitStream, oneRole, tenant)"} {
		if !strings.Contains(src, want) {
			t.Errorf("migrations.go lacks %q:\n%s", want, src)
		}
	}
	if out, err := format.Source(on[migrations]); err != nil || string(out) != src {
		t.Errorf("migrations.go is not gofmt-clean: %v", err)
	}
	for p, b := range on {
		if p != migrations && p != "tenantkit.sum" && string(off[p]) != string(b) {
			t.Errorf("the option changes %s", p)
		}
	}
	if len(on) != len(off) {
		t.Errorf("the option renders %d files, without it %d", len(on), len(off))
	}
}
