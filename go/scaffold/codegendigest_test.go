package scaffold

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const testDigest = "sha256:59f1e52196d1c1e29c0cd643485eb4ff4f0e937340c5f006145f94a1c2e72c0a"

// stubDigest replaces the registry lookup for the test and returns the versions it was asked for.
func stubDigest(t *testing.T, digest string, err error) *[]string {
	t.Helper()
	var asked []string
	old := resolveCodegenDigest
	resolveCodegenDigest = func(_ context.Context, version string) (string, error) {
		asked = append(asked, version)
		return digest, err
	}
	t.Cleanup(func() { resolveCodegenDigest = old })
	return &asked
}

// A tenant with codegen_digest runs the codegen image by digest in CI; without it, by tag as before (plan 2.8).
func TestCIRunsTheCodegenImageByDigest(t *testing.T) {
	ci := func(config string) string {
		cfg, err := ParseConfig([]byte(config))
		if err != nil {
			t.Fatal(err)
		}
		files, err := Render(cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if f.Path == ".github/workflows/ci.yml" {
				return string(f.Data)
			}
		}
		t.Fatal("no ci.yml")
		return ""
	}
	image := codegenRepository + ":v0.0.0"
	if got := ci(baseConfig); !strings.Contains(got, "  CODEGEN_IMAGE: "+image+"\n") {
		t.Errorf("without codegen_digest, ci.yml does not name %s alone", image)
	}
	if got := ci(baseConfig + "codegen_digest: " + testDigest + "\n"); !strings.Contains(got, "  CODEGEN_IMAGE: "+image+"@"+testDigest+"\n") {
		t.Errorf("with codegen_digest, ci.yml does not name %s@%s", image, testDigest)
	}
	for _, bad := range []string{"sha256:abc", strings.TrimPrefix(testDigest, "sha256:"), "sha512:" + strings.Repeat("0", 64), "latest"} {
		if _, err := ParseConfig([]byte(baseConfig + "codegen_digest: " + bad + "\n")); err == nil || !strings.Contains(err.Error(), "codegen_digest") {
			t.Errorf("codegen_digest %q: got %v, want it refused", bad, err)
		}
	}
}

// The lookup asks the registry for a pull token, then for the manifest at the version, and believes only a sha256
// digest on a 200.
func TestRegistryDigest(t *testing.T) {
	path := strings.SplitN(codegenRepository, "/", 2)[1]
	serve := func(t *testing.T, manifest http.HandlerFunc) {
		t.Helper()
		mux := http.NewServeMux()
		mux.HandleFunc("GET /token", func(w http.ResponseWriter, r *http.Request) {
			if manifest == nil {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if got := r.URL.Query().Get("scope"); got != "repository:"+path+":pull" {
				t.Errorf("token scope %q", got)
			}
			w.Write([]byte(`{"token":"t0"}`))
		})
		mux.HandleFunc("HEAD /v2/"+path+"/manifests/{ref}", func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer t0" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if !strings.Contains(strings.Join(r.Header.Values("Accept"), ","), "application/vnd.oci.image.index.v1+json") {
				t.Errorf("the manifest request does not accept an image index: %q", r.Header.Values("Accept"))
			}
			manifest(w, r)
		})
		srv := httptest.NewServer(mux)
		old := codegenRegistry
		codegenRegistry = srv.URL
		t.Cleanup(func() { codegenRegistry = old; srv.Close() })
	}
	for name, c := range map[string]struct {
		manifest http.HandlerFunc
		want     string
		wantErr  string
	}{
		"the released version's digest": {func(w http.ResponseWriter, r *http.Request) {
			if r.PathValue("ref") != "v1.6.0" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Docker-Content-Digest", testDigest)
		}, testDigest, ""},
		"a version with no image": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) },
			"", "no such image"},
		"no token": {nil, "", "token endpoint"},
		"a registry fault": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) },
			"", "502"},
		"an answer without a digest": {func(http.ResponseWriter, *http.Request) {}, "", `digest ""`},
		"a digest that is not sha256": {func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Docker-Content-Digest", "md5:abc")
		}, "", "md5:abc"},
	} {
		t.Run(name, func(t *testing.T) {
			serve(t, c.manifest)
			got, err := registryDigest(context.Background(), "v1.6.0")
			if got != c.want || (err == nil) != (c.wantErr == "") || (err != nil && !strings.Contains(err.Error(), c.wantErr)) {
				t.Errorf("got %q, %v; want %q, error containing %q", got, err, c.want, c.wantErr)
			}
		})
	}
}

// pinCodegen, the edit Upgrade applies to tenantkit.yaml (an Upgrade that asks the registry needs a released kit, which
// no test has), writes the new version's digest, replaces an older version's, keeps the one it has for an unchanged
// version without asking, and with the kit module replaced names none; a failed lookup is its error.
func TestUpgradePinsTheCodegenImage(t *testing.T) {
	released := "module example.com/t\n\ngo 1.27\n\nrequire " + KitModule + " v1.6.0\n"
	old := "sha256:" + strings.Repeat("0", 64)
	for name, c := range map[string]struct {
		gomod, config string
		lookupErr     error
		want          string
		asked         int
	}{
		"a released kit, no digest yet":   {released, "kit: v1.5.4\nname: t\n", nil, "kit: v1.5.4\nname: t\ncodegen_digest: " + testDigest + "\n", 1},
		"a released kit, an older digest": {released, "kit: v1.5.4\ncodegen_digest: " + old + "\nname: t\n", nil, "kit: v1.5.4\ncodegen_digest: " + testDigest + "\nname: t\n", 1},
		"a replaced kit":                  {released + "\nreplace " + KitModule + " => \"/src/kit/go\"\n", "kit: v1.5.4\ncodegen_digest: " + old + "\nname: t\n", nil, "kit: v1.5.4\nname: t\n", 0},
		"a replaced kit, in a block":      {released + "\nreplace (\n\t" + KitModule + " v1.6.0 => ../kit/go\n)\n", "kit: v1.5.4\nname: t\n", nil, "kit: v1.5.4\nname: t\n", 0},
		"another module replaced":         {released + "\nreplace example.com/other => ../other\n", "kit: v1.5.4\nname: t\n", nil, "kit: v1.5.4\nname: t\ncodegen_digest: " + testDigest + "\n", 1},
		"the lookup fails":                {released, "kit: v1.5.4\nname: t\n", errors.New("no such image"), "", 1},
		"the same version, its digest":    {released, "kit: v1.6.0\ncodegen_digest: " + old + "\nname: t\n", nil, "kit: v1.6.0\ncodegen_digest: " + old + "\nname: t\n", 0},
		"the same version, no digest yet": {released, "kit: v1.6.0\nname: t\n", nil, "kit: v1.6.0\nname: t\ncodegen_digest: " + testDigest + "\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(c.gomod), 0o644); err != nil {
				t.Fatal(err)
			}
			asked := stubDigest(t, testDigest, c.lookupErr)
			var doc yaml.Node
			if err := yaml.Unmarshal([]byte(c.config), &doc); err != nil {
				t.Fatal(err)
			}
			err := pinCodegen(context.Background(), dir, &doc, mappingValue(&doc, "kit").Value, "v1.6.0")
			if len(*asked) != c.asked || (c.asked == 1 && (*asked)[0] != "v1.6.0") {
				t.Errorf("the registry was asked for %v", *asked)
			}
			if c.lookupErr != nil {
				if !errors.Is(err, c.lookupErr) {
					t.Errorf("got %v, want the lookup's error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			out, err := yaml.Marshal(&doc)
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", out, c.want)
			}
		})
	}
}

// withCodegenDigest, which New applies without a kit path, adds the digest as the last key, drops trailing blank
// lines and leaves the caller's bytes alone; a configuration that names a digest is not looked up; New with a kit
// path never asks, and New without one writes nothing when the lookup fails (plan 2.8, decision D16).
func TestNewPinsTheCodegenImage(t *testing.T) {
	cfg, err := ParseConfig([]byte(baseConfig))
	if err != nil {
		t.Fatal(err)
	}
	asked := stubDigest(t, testDigest, nil)
	// As os.ReadFile returns it: spare capacity after the content, which an append in place would write into.
	in := append(make([]byte, 0, 4096), baseConfig+"\n\n"...)
	out, pinned, err := withCodegenDigest(context.Background(), in, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if string(in) != baseConfig+"\n\n" {
		t.Errorf("the given configuration was changed: %q", in)
	}
	if want := baseConfig + "codegen_digest: " + testDigest + "\n"; string(out) != want || pinned.CodegenDigest != testDigest {
		t.Errorf("got %q (digest %q), want %q", out, pinned.CodegenDigest, want)
	}
	if len(*asked) != 1 || (*asked)[0] != cfg.Kit {
		t.Errorf("the registry was asked for %v, want %s once", *asked, cfg.Kit)
	}
	given := []byte(baseConfig + "codegen_digest: sha256:" + strings.Repeat("1", 64) + "\n")
	if cfg, err = ParseConfig(given); err != nil {
		t.Fatal(err)
	}
	if out, _, err := withCodegenDigest(context.Background(), given, cfg); err != nil || string(out) != string(given) || len(*asked) != 1 {
		t.Errorf("a configuration with a digest: got %q, %v, lookups %v", out, err, *asked)
	}
	newRepo(t, baseConfig)
	if len(*asked) != 1 {
		t.Errorf("new with a kit path asked the registry: %v", *asked)
	}
	stubDigest(t, "", errors.New("registry down"))
	dir := filepath.Join(t.TempDir(), "repo")
	if err := New(context.Background(), dir, []byte(baseConfig), NewOptions{}); err == nil || !strings.Contains(err.Error(), "registry down") {
		t.Errorf("new without a kit path and without a registry: got %v", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a failed lookup left %s behind (%v)", dir, err)
	}
}
