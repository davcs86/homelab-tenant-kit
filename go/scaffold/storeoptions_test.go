package scaffold

import (
	"strings"
	"testing"
)

// storeOptionsBase is a SQLite tenant without store_options.
const storeOptionsBase = "kit: v0.0.0\nname: reports\nrepository: github.com/example/reports\nimage: {registry: ghcr.io/example}\n" +
	"parts: [api]\nstore: sqlite\nidentity: [local]\nacl: {resource_grants: false}\nservice_auth: token\nexposure: private\n"

// TestStoreOptionsRefusedWithPostgres: store_options (spec 2026-12-09 G22) are SQLite's, so postgres refuses them as it
// refuses backup: false; an unknown option is refused by name.
func TestStoreOptionsRefusedWithPostgres(t *testing.T) {
	postgres := strings.Replace(storeOptionsBase, "store: sqlite", "store: postgres", 1)
	for _, c := range []struct{ config, want string }{
		{postgres + "store_options: {secure_delete: true}\n",
			"store_options.secure_delete needs store sqlite: postgres has no such setting"},
		{storeOptionsBase + "store_options: {vacuum: true}\n", "field vacuum not found"},
		{storeOptionsBase + "store_options: {secure_delete: yes please}\n", "cannot unmarshal"},
	} {
		if _, err := ParseConfig([]byte(c.config)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error containing %q", c.config, err, c.want)
		}
	}
	for _, config := range []string{
		storeOptionsBase + "store_options: {secure_delete: true}\n",
		storeOptionsBase + "store_options: {secure_delete: false}\n",
		storeOptionsBase + "store_options: {}\n",
		postgres + "store_options: {secure_delete: false}\n",
	} {
		if _, err := ParseConfig([]byte(config)); err != nil {
			t.Errorf("%s: refused: %v", config, err)
		}
	}
	cfg, err := ParseConfig([]byte(storeOptionsBase + "store_options: {secure_delete: true}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.StoreOptions.SecureDelete {
		t.Error("store_options.secure_delete: true parsed as false")
	}
}

// TestSecureDeleteIsRenderedOnlyWhenSet: without the option main.go opens the store as v1.2 did; with it, the store
// config asks for secure_delete.
func TestSecureDeleteIsRenderedOnlyWhenSet(t *testing.T) {
	const main = "api/cmd/reports-api/main.go"
	render := func(config string) string {
		t.Helper()
		cfg, err := ParseConfig([]byte(config))
		if err != nil {
			t.Fatal(err)
		}
		files, err := Render(cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f.Path == main {
				return string(f.Data)
			}
		}
		t.Fatalf("%s is not rendered", main)
		return ""
	}
	const v12 = `store.Open(ctx, store.Config{Driver: "sqlite", DataDir: cfg.DataDir, Name: "reports"})`
	for _, config := range []string{storeOptionsBase, storeOptionsBase + "store_options: {secure_delete: false}\n"} {
		got := render(config)
		if !strings.Contains(got, v12) || strings.Contains(got, "SecureDelete") {
			t.Errorf("%s: main.go does not open the store as v1.2 did", config)
		}
	}
	want := `store.Open(ctx, store.Config{Driver: "sqlite", DataDir: cfg.DataDir, Name: "reports", SecureDelete: true})`
	if got := render(storeOptionsBase + "store_options: {secure_delete: true}\n"); !strings.Contains(got, want) {
		t.Errorf("with secure_delete, main.go lacks %q", want)
	}
}
