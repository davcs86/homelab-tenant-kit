package scaffold

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// v110TenantFiles are the tenant-owned files kit v1.1.0 added.
var v110TenantFiles = []string{
	"api/internal/legacy/import.go",
	"api/internal/listeners/listeners.go",
	"api/internal/tasks/tasks.go",
	"scripts/smoke-contract.sh",
}

// replaced moves each of the sample's tenant-owned files to a name of the tenant's own, as a tenant that replaced the
// sample does (its 0001 migration then clashes with the sample's); "" deletes the file.
var replaced = map[string]string{
	"api/internal/store/items.go":                  "api/internal/store/events.go",
	"api/internal/store/migrations/0001_items.sql": "api/internal/store/migrations/0001_events.sql",
}

// tenantAt generates a tenant at kit version, then moves its files as moves says.
func tenantAt(t *testing.T, version string, moves map[string]string) string {
	t.Helper()
	dir := newRepo(t, strings.Replace(baseConfig, "kit: v0.0.0", "kit: "+version, 1))
	for from, to := range moves {
		from = filepath.Join(dir, filepath.FromSlash(from))
		var err error
		if to == "" {
			err = os.Remove(from)
		} else {
			err = os.Rename(from, filepath.Join(dir, filepath.FromSlash(to)))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func exists(t *testing.T, dir, p string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// TestUpgradeFromV100KeepsReplacedTenantFilesAway: a v1.0.0 tenant that replaced the sample's store upgrades without
// getting it back, and gains the files v1.1.0 added.
func TestUpgradeFromV100KeepsReplacedTenantFilesAway(t *testing.T) {
	moves := maps.Clone(replaced)
	for _, p := range v110TenantFiles {
		moves[p] = "" // not yet written by v1.0.0
	}
	dir := tenantAt(t, "v1.0.0", moves)
	if err := Upgrade(context.Background(), dir, "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	for _, p := range slices.Sorted(maps.Keys(replaced)) {
		if exists(t, dir, p) {
			t.Errorf("upgrade re-created %s, which the tenant replaced", p)
		}
	}
	for _, p := range v110TenantFiles {
		if !exists(t, dir, p) {
			t.Errorf("upgrade from v1.0.0 did not add %s", p)
		}
	}
}

// TestUpgradeFromV110AddsNoTenantFile: a tenant whose kit already wrote every tenant-owned file gets none back.
func TestUpgradeFromV110AddsNoTenantFile(t *testing.T) {
	moves := maps.Clone(replaced)
	maps.Copy(moves, map[string]string{
		"api/internal/legacy/import.go":       "api/internal/legacy/source.go",
		"api/internal/listeners/listeners.go": "api/internal/listeners/ingest.go",
		"api/internal/tasks/tasks.go":         "api/internal/tasks/jobs.go",
		"scripts/smoke-contract.sh":           "",
	})
	for _, from := range []string{"v1.1.0", "v1.1.1-0.20261209000000-0123456789ab"} {
		t.Run(from, func(t *testing.T) {
			dir := tenantAt(t, from, moves)
			if err := Upgrade(context.Background(), dir, "v1.1.1"); err != nil {
				t.Fatal(err)
			}
			for _, p := range slices.Sorted(maps.Keys(moves)) {
				if exists(t, dir, p) {
					t.Errorf("upgrade from %s re-created %s, which the tenant replaced", from, p)
				}
			}
		})
	}
}

// TestTenantFilesSinceIsComplete: each covering configuration's tenant-owned files are those of its v1.0.0 render, or
// tenantFilesSince names the later kit that added them; no listed file was in a v1.0.0 render; and those
// configurations render every tenant-owned template.
func TestTenantFilesSinceIsComplete(t *testing.T) {
	root := filepath.Join(kitPath, "..", "testdata")
	digests, err := filepath.Glob(filepath.Join(root, "v1.0.0", "*.digests"))
	if err != nil || len(digests) == 0 {
		t.Fatalf("no v1.0.0 digests: %v", err)
	}
	var templateFiles []string
	err = fs.WalkDir(templates, "templates", func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.Split(p, "/")[2] == "tenant" {
			templateFiles = append(templateFiles, p)
		}
		return err
	})
	if err != nil || len(templateFiles) == 0 {
		t.Fatalf("tenant-owned templates %v: %v", templateFiles, err)
	}
	renderedTemplates := map[string]bool{}
	v100Any := map[string]bool{}
	for _, d := range digests {
		name := strings.TrimSuffix(filepath.Base(d), ".digests")
		b, err := os.ReadFile(d)
		if err != nil {
			t.Fatal(err)
		}
		v100 := map[string]bool{}
		for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if f := strings.SplitN(line, "  ", 3); len(f) == 3 && f[1] == "tenant" {
				v100[f[2]] = true
				v100Any[f[2]] = true
			}
		}
		for p := range tenantFilesSince {
			if v100[p] {
				t.Errorf("%s: tenantFilesSince lists %s, but v1.0.0 wrote it", name, p)
			}
		}
		cfgBytes, err := os.ReadFile(filepath.Join(root, "configs", name+".yaml"))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := ParseConfig(cfgBytes)
		if err != nil {
			t.Fatal(err)
		}
		files, err := Render(cfg)
		if err != nil {
			t.Fatal(err)
		}
		tenant := map[string]bool{}
		for _, f := range files {
			if f.Owner != Tenant {
				continue
			}
			tenant[f.Path] = true
			if _, listed := tenantFilesSince[f.Path]; !listed && !v100[f.Path] {
				t.Errorf("%s: %s is tenant-owned and not in the v1.0.0 render; list it in tenantFilesSince", name, f.Path)
			}
		}
		d := newData(cfg)
		for _, tf := range templateFiles {
			rel := strings.TrimSuffix(strings.Join(strings.Split(tf, "/")[3:], "/"), ".tmpl")
			if tenant[strings.NewReplacer("__name__", d.Name, "__pkg__", d.Pkg).Replace(rel)] {
				renderedTemplates[tf] = true
			}
		}
	}
	// A key added after v1.0.0 renders its tenant-owned templates only in the covering configurations that set it.
	for name, b := range coveringSet(t) {
		cfg, err := ParseConfig(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		files, err := Render(cfg)
		if err != nil {
			t.Fatal(err)
		}
		d := newData(cfg)
		for _, f := range files {
			if f.Owner != Tenant {
				continue
			}
			if _, listed := tenantFilesSince[f.Path]; !listed && !v100Any[f.Path] {
				t.Errorf("%s: %s is tenant-owned and in no v1.0.0 render; list it in tenantFilesSince", name, f.Path)
			}
			for _, tf := range templateFiles {
				rel := strings.TrimSuffix(strings.Join(strings.Split(tf, "/")[3:], "/"), ".tmpl")
				if strings.NewReplacer("__name__", d.Name, "__pkg__", d.Pkg).Replace(rel) == f.Path {
					renderedTemplates[tf] = true
				}
			}
		}
	}
	for _, tf := range templateFiles {
		if !renderedTemplates[tf] {
			t.Errorf("no covering configuration renders %s", tf)
		}
	}
	for _, p := range slices.Sorted(maps.Keys(tenantFilesSince)) {
		if !slices.ContainsFunc(templateFiles, func(tf string) bool { return strings.HasSuffix(tf, "/tenant/"+p+".tmpl") }) {
			t.Errorf("tenantFilesSince lists %s, which no template writes", p)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	ordered := []string{
		"v0.0.0",
		"v0.0.1",
		"v1.0.0-rc.1",
		"v1.0.0",
		"v1.0.1-0.20261209000000-0123456789ab",
		"v1.0.1",
		"v1.1.0-0.20261201000000-0123456789ab",
		"v1.1.0-rc.1",
		"v1.1.0-rc.1.1",
		"v1.1.0-rc.2",
		"v1.1.0-rc.10",
		"v1.1.0",
		"v1.1.1-0.20261209000000-0123456789ab",
		"v1.1.1",
		"v1.10.0",
		"v2.0.0",
	}
	for i, a := range ordered {
		for j, b := range ordered {
			if got, want := compareVersions(a, b), min(max(i-j, -1), 1); got != want {
				t.Errorf("compareVersions(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
}

// roleLossHook is the tenant-owned role-loss hook v1.3.0 added (spec 2026-12-09 §6.9).
const roleLossHook = "api/internal/hooks/roleloss.go"

// TestUpgradeAddsRoleLossHookOnce: a tenant from before v1.3.0 gains the no-op role-loss hook, the bytes a new tenant
// gets; an edit the tenant then makes survives the next upgrade, and a tenant that moved it gets nothing back.
func TestUpgradeAddsRoleLossHookOnce(t *testing.T) {
	for _, from := range []string{"v1.0.0", "v1.1.0", "v1.2.0"} {
		t.Run(from, func(t *testing.T) {
			moves := map[string]string{roleLossHook: ""}
			if from == "v1.0.0" {
				for _, p := range v110TenantFiles {
					moves[p] = ""
				}
			}
			dir := tenantAt(t, from, moves)
			if err := Upgrade(context.Background(), dir, "v1.3.0"); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(roleLossHook)))
			if err != nil {
				t.Fatalf("upgrade from %s did not add the hook: %v", from, err)
			}
			want, err := os.ReadFile(filepath.Join(newRepo(t, baseConfig), filepath.FromSlash(roleLossHook)))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Fatalf("the added hook differs from a new tenant's:\n%s", got)
			}
			edited := append(got, []byte("\n// the tenant's edit\n")...)
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(roleLossHook)), edited, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Upgrade(context.Background(), dir, "v1.3.1"); err != nil {
				t.Fatal(err)
			}
			if again, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(roleLossHook))); err != nil || string(again) != string(edited) {
				t.Fatalf("a second upgrade rewrote the hook: %v\n%s", err, again)
			}
		})
	}
	// A v1.3.0 tenant that moved the hook into a file of its own does not get the default back.
	dir := tenantAt(t, "v1.3.0", map[string]string{roleLossHook: "api/internal/hooks/cleanup.go"})
	if err := Upgrade(context.Background(), dir, "v1.3.1"); err != nil {
		t.Fatal(err)
	}
	if exists(t, dir, roleLossHook) {
		t.Fatal("upgrade from v1.3.0 re-created the hook the tenant moved")
	}
}

// errorPages are the tenant-owned error pages v1.7.0 added (UX audit 2026-12-23, KIT-03).
var errorPages = []string{"ui/src/routes/+error.svelte", "ui/src/error.html"}

// TestUpgradeAddsTheErrorPagesUnlessTheTenantHasThem: a tenant from before v1.7.0 gains the two pages, the bytes a new
// tenant gets; one that has pages of its own keeps them, both or either.
func TestUpgradeAddsTheErrorPagesUnlessTheTenantHasThem(t *testing.T) {
	config := strings.Replace(baseConfig, "parts: [api]", "parts: [api, ui]", 1)
	fresh := newRepo(t, config)
	for _, own := range [][]string{nil, errorPages, errorPages[:1], errorPages[1:]} {
		t.Run(fmt.Sprintf("own %v", own), func(t *testing.T) {
			dir := newRepo(t, strings.Replace(config, "kit: v0.0.0", "kit: v1.6.0", 1))
			for _, p := range errorPages { // not yet written by v1.6.0
				if err := os.Remove(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
					t.Fatal(err)
				}
			}
			const mine = "<p>the tenant's own</p>\n"
			for _, p := range own {
				if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(mine), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := Upgrade(context.Background(), dir, "v1.7.0"); err != nil {
				t.Fatal(err)
			}
			for _, p := range errorPages {
				want := mine
				if !slices.Contains(own, p) {
					b, err := os.ReadFile(filepath.Join(fresh, filepath.FromSlash(p)))
					if err != nil {
						t.Fatal(err)
					}
					want = string(b)
				}
				got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
				if err != nil || string(got) != want {
					t.Errorf("after the upgrade %s: %v\n%s", p, err, got)
				}
			}
		})
	}
}

// TestUpgradeKeepsAnExistingHook: a hook the tenant already holds at that path, from any release, is never rewritten.
func TestUpgradeKeepsAnExistingHook(t *testing.T) {
	const own = `// Package hooks is the tenant's.
package hooks

import (
	"context"
	"database/sql"
)

// RoleLoss deletes nothing yet.
func RoleLoss(ctx context.Context, tx *sql.Tx, userID string, oldRoles, newRoles []string) error { return nil }
`
	for _, from := range []string{"v1.2.0", "v1.3.0"} {
		t.Run(from, func(t *testing.T) {
			dir := tenantAt(t, from, nil)
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(roleLossHook)), []byte(own), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Upgrade(context.Background(), dir, "v1.3.1"); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(roleLossHook))); err != nil || string(got) != own {
				t.Fatalf("upgrade from %s rewrote the tenant's hook: %v\n%s", from, err, got)
			}
		})
	}
}
