package scaffold

import (
	"context"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// userCreatedHook is the tenant-owned user-created hook v1.4.2 adds (owner decision 2026-12-16).
const userCreatedHook = "api/internal/hooks/usercreated.go"

// TestUserCreatedHookTemplate: every covering configuration renders the tenant-owned no-op user-created hook,
// gofmt-clean, and a main.go that installs it (identity.SetUserCreatedHook) before anything opens the store, so the
// admin CLI, the admin RPCs and a first sign-in all run it.
func TestUserCreatedHookTemplate(t *testing.T) {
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
				case f.Path == userCreatedHook:
					if f.Owner != Tenant {
						t.Errorf("%s is kit-owned; the hook is the tenant's", f.Path)
					}
					hook = string(f.Data)
				case f.Path == "api/cmd/"+cfg.Name+"-api/main.go":
					main = string(f.Data)
				}
			}
			for _, want := range []string{"package hooks\n", `"` + KitModule + `/identity"`,
				"func UserCreated(ctx context.Context, tx *sql.Tx, u identity.CreatedUser) error {\n\treturn nil\n}\n"} {
				if !strings.Contains(hook, want) {
					t.Errorf("%s lacks %q:\n%s", userCreatedHook, want, hook)
				}
			}
			if out, err := format.Source([]byte(hook)); err != nil || string(out) != hook {
				t.Errorf("%s is not gofmt-clean: %v", userCreatedHook, err)
			}
			install := strings.Index(main, "\tidentity.SetUserCreatedHook(hooks.UserCreated)\n")
			if install < 0 || strings.Count(main, "SetUserCreatedHook") != 1 || install > strings.Index(main, "\topen := func(") {
				t.Error("main.go does not install the user-created hook once, before the store opens")
			}
		})
	}
}

// TestUpgradeAddsUserCreatedHookOnce: a tenant from before v1.4.2 gains the no-op user-created hook, the bytes a new
// tenant gets; an edit the tenant then makes survives the next upgrade, and a hook the tenant already holds at that
// path is never rewritten.
func TestUpgradeAddsUserCreatedHookOnce(t *testing.T) {
	want, err := os.ReadFile(filepath.Join(newRepo(t, baseConfig), filepath.FromSlash(userCreatedHook)))
	if err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{"v1.0.0", "v1.3.5", "v1.4.0", "v1.4.1"} {
		t.Run(from, func(t *testing.T) {
			moves := map[string]string{userCreatedHook: ""}
			if from == "v1.0.0" {
				for _, p := range v110TenantFiles {
					moves[p] = ""
				}
				moves[roleLossHook] = ""
			}
			if from == "v1.0.0" || from == "v1.3.5" {
				moves[preChangeHook] = ""
			}
			dir := tenantAt(t, from, moves)
			if err := Upgrade(context.Background(), dir, "v1.4.2"); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(userCreatedHook)))
			if err != nil {
				t.Fatalf("upgrade from %s did not add the hook: %v", from, err)
			}
			if string(got) != string(want) {
				t.Fatalf("the added hook differs from a new tenant's:\n%s", got)
			}
			edited := append(got, []byte("\n// the tenant's edit\n")...)
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(userCreatedHook)), edited, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Upgrade(context.Background(), dir, "v1.4.3"); err != nil {
				t.Fatal(err)
			}
			if again, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(userCreatedHook))); err != nil || string(again) != string(edited) {
				t.Fatalf("a second upgrade rewrote the hook: %v\n%s", err, again)
			}
		})
	}
	const own = "package hooks\n\n// UserCreated is the tenant's own.\nfunc UserCreated() {}\n"
	dir := tenantAt(t, "v1.4.1", nil)
	if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(userCreatedHook)), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v1.4.2"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(userCreatedHook))); err != nil || string(got) != own {
		t.Fatalf("upgrade rewrote the tenant's hook: %v\n%s", err, got)
	}
}
