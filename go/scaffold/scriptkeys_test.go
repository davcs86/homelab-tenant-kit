package scaffold

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/davcs86/homelab-tenant-kit/go/acl"
	"github.com/davcs86/homelab-tenant-kit/go/rpc"
)

// keyedClasses are the service classes the script tests declare: the stubs print them for go tool tenantkit roles
// service-classes, as a tenant's api/acl/roles.yaml with these classes would.
var keyedClasses = []string{"app", "smtp-relay"}

// checkServiceKeys holds raw to what the kit's scripts give the API for keyedClasses: a SERVICE_KEYS serve accepts
// for a role set declaring them, one entry per class under the class's name, each key of 32 or more characters and
// its own. It returns the keys.
func checkServiceKeys(t *testing.T, raw string) []string {
	t.Helper()
	var classes strings.Builder
	for _, c := range keyedClasses {
		classes.WriteString("  " + c + ": [item:read]\n")
	}
	roles, err := acl.LoadRoles(fstest.MapFS{"roles.yaml": {Data: []byte("roles:\n  admin: [item:read]\nservice_classes:\n" + classes.String())}}, "roles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rpc.ParseServiceKeys(raw, roles); err != nil {
		t.Fatalf("serve would refuse the generated SERVICE_KEYS: %v", err)
	}
	var entries map[string]struct{ Key, Class string }
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		t.Fatal(err)
	}
	var names, keys []string
	for name, e := range entries {
		names = append(names, name)
		if e.Class != name {
			t.Errorf("service %s has class %s, want its own name", name, e.Class)
		}
		if len(e.Key) < 32 {
			t.Errorf("service %s has a key of %d characters, want 32 or more", name, len(e.Key))
		}
		keys = append(keys, e.Key)
	}
	if slices.Sort(names); !slices.Equal(names, keyedClasses) {
		t.Errorf("SERVICE_KEYS names %v, want one service per class %v", names, keyedClasses)
	}
	if len(slices.Compact(slices.Sorted(slices.Values(keys)))) != len(keys) {
		t.Error("two services share a key")
	}
	return keys
}

// servingRuns are the docker runs of the API image in a smoke's calls that start serve (the legacy-data and import
// runs with sqlite, and serve itself), not the admin CLI.
func servingRuns(log string) []string {
	var runs []string
	for _, line := range strings.Split(log, "\n") {
		if strings.HasPrefix(line, "docker run ") && strings.HasSuffix(line, " smoke-image") {
			runs = append(runs, line)
		}
	}
	return runs
}

// envValues returns the values a docker run line passes with -e for name.
func envValues(line, name string) []string {
	var out []string
	f := strings.Fields(line)
	for i := 1; i < len(f); i++ {
		if f[i-1] == "-e" && strings.HasPrefix(f[i], name+"=") {
			out = append(out, strings.TrimPrefix(f[i], name+"="))
		}
	}
	return out
}

// TestSmokeGivesTheAPIServiceKeys (owner decision 2026-12-11): when api/acl/roles.yaml declares service_classes, read at
// run time with go tool tenantkit roles service-classes, every docker run of the API image that starts serve carries
// a throwaway SERVICE_KEYS with a key of each class, which serve accepts; no key is printed. Without classes no run
// carries SERVICE_KEYS, as before. SMOKE_ENV's own SERVICE_KEYS wins: the smoke then makes none. A role set the read
// refuses stops the smoke before any container.
func TestSmokeGivesTheAPIServiceKeys(t *testing.T) {
	for name, c := range map[string]struct {
		config string
		serves int
	}{
		"sqlite":       {baseConfig, 3},
		"postgres mcp": {strings.Replace(mcpConfig, "store: sqlite", "store: postgres", 1), 1},
	} {
		t.Run(name, func(t *testing.T) {
			classes := "SERVICE_CLASSES=" + strings.Join(keyedClasses, " ")
			stdout, stderr, log, err := runSmoke(t, c.config, []byte(otherContract), classes)
			if err != nil {
				t.Fatalf("smoke: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
			}
			runs := servingRuns(log)
			if len(runs) != c.serves {
				t.Fatalf("%d docker runs start serve, want %d:\n%s", len(runs), c.serves, log)
			}
			var first string
			for _, run := range runs {
				values := envValues(run, "SERVICE_KEYS")
				if len(values) != 1 {
					t.Fatalf("a run that starts serve passes SERVICE_KEYS %d times, want once:\n  %s", len(values), run)
				}
				if first == "" {
					first = values[0]
				} else if values[0] != first {
					t.Errorf("the runs that start serve pass different SERVICE_KEYS")
				}
			}
			for _, key := range checkServiceKeys(t, first) {
				if strings.Contains(stdout+stderr, key) {
					t.Error("the smoke printed a service key")
				}
			}
			for _, line := range strings.Split(log, "\n") {
				if strings.Contains(line, "smoke-image admin") && strings.Contains(line, "SERVICE_KEYS") {
					t.Errorf("an admin call carries SERVICE_KEYS, which only serve reads:\n  %s", line)
				}
			}

			stdout, stderr, log, err = runSmoke(t, c.config, []byte(otherContract))
			if err != nil {
				t.Fatalf("without classes: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
			}
			if strings.Contains(log, "SERVICE_KEYS") {
				t.Errorf("without service_classes a run carries SERVICE_KEYS:\n%s", log)
			}

			own := `{"mine":{"key":"tenant-service-key-0123456789abcdef","class":"app"}}`
			stdout, stderr, log, err = runSmoke(t, c.config, []byte(otherContract+"SMOKE_ENV=('SERVICE_KEYS="+own+"')\n"), classes)
			if err != nil {
				t.Fatalf("with SMOKE_ENV's SERVICE_KEYS: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
			}
			for _, run := range servingRuns(log) {
				if values := envValues(run, "SERVICE_KEYS"); !slices.Equal(values, []string{own}) {
					t.Errorf("with SMOKE_ENV's SERVICE_KEYS a run that starts serve passes %q, want only the tenant's:\n  %s", values, run)
				}
			}

			_, stderr, log, err = runSmoke(t, c.config, []byte(otherContract), classes, "ROLES_FAIL=1")
			if err == nil || !strings.Contains(stderr, "FAIL roles") || strings.Contains(log, "docker run") {
				t.Errorf("a role set the read refuses: err %v, stderr %q, calls:\n%s\nwant FAIL roles before any container", err, stderr, log)
			}
		})
	}
}

// e2eStubs stand in for go, curl, pnpm and node so that scripts/ui-e2e.sh runs without a browser: go build writes an
// API that answers the admin CLI as a fresh tenant does (admin roles: ADMIN_ROLES's lines instead, when set) and, at serve, writes the SERVICE_KEYS it was given, if any, to
// KEYS_OUT, and its whole environment to ENV_OUT when set, logs a line, then waits to be stopped; go tool tenantkit roles service-classes prints the words of SERVICE_CLASSES, or
// fails with ROLES_FAIL; curl and node succeed; pnpm succeeds, except that with PLAYWRIGHT_FAIL a playwright test run
// leaves a failed test's screenshot in ui/test-results and fails, as Playwright does.
var e2eStubs = map[string]string{
	"go": `case "$1" in
build)
  while [ "$1" != -o ]; do shift; done
  cat >"$2" <<'API'
#!/usr/bin/env bash
case "$1 ${2:-}" in
"admin roles")
  echo "NAME PERMISSIONS"
  if [ -n "${ADMIN_ROLES:-}" ]; then printf '%s\n' "$ADMIN_ROLES"; else echo "admin item:read,tenantkit_users:manage"; echo "member item:read"; fi ;;
"admin create") cat >/dev/null ;;
"serve ")
  if [ "${SERVICE_KEYS+set}" = set ]; then printf '%s' "$SERVICE_KEYS" >"$KEYS_OUT"; fi
  if [ -n "${ENV_OUT:-}" ]; then env >"$ENV_OUT"; fi
  echo '{"level":"INFO","msg":"serve stub started"}'
  exec sleep 60 ;;
esac
API
  chmod +x "$2" ;;
tool)
  [ "$*" = "tool tenantkit roles service-classes" ] || { echo "go stub: unexpected go $*" >&2; exit 2; }
  [ -z "${ROLES_FAIL:-}" ] || { echo "roles: api/acl/roles.yaml: service_classes.App: name \"App\" must match" >&2; exit 1; }
  for class in ${SERVICE_CLASSES:-}; do echo "$class"; done ;;
*) echo "go stub: unexpected go $*" >&2; exit 2 ;;
esac
`,
	"curl": "exit 0\n",
	"pnpm": `if [ -n "${PLAYWRIGHT_FAIL:-}" ] && [ "$1 $2 $3" = "exec playwright test" ]; then
  mkdir -p test-results/overview-sent && printf 'png' >test-results/overview-sent/test-failed-1.png
  echo "1 failed" >&2
  exit 1
fi
exit 0
`,
	"node": "exit 0\n",
}

// runE2E runs config's rendered scripts/ui-e2e.sh against e2eStubs with env added to its environment, and returns
// what it printed and the SERVICE_KEYS serve was given (absent: none).
func runE2E(t *testing.T, config string, env ...string) (stdout, stderr string, keys *string, err error) {
	t.Helper()
	return runE2EWith(t, config, "", env...)
}

// runE2EWith is runE2E with contract, when not empty, as scripts/smoke-contract.sh.
func runE2EWith(t *testing.T, config, contract string, env ...string) (stdout, stderr string, keys *string, err error) {
	t.Helper()
	files := rendered(t, config)
	dir := t.TempDir()
	bin, scripts := filepath.Join(dir, "bin"), filepath.Join(dir, "scripts")
	for _, d := range []string{bin, scripts, filepath.Join(dir, "ui")} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range e2eStubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/usr/bin/env bash\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(scripts, "ui-e2e.sh"), files["scripts/ui-e2e.sh"], 0o755); err != nil {
		t.Fatal(err)
	}
	if contract != "" {
		if err := os.WriteFile(filepath.Join(scripts, "smoke-contract.sh"), []byte(contract), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "keys")
	cmd := exec.Command("bash", "scripts/ui-e2e.sh")
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "SERVICE_KEYS=") })
	cmd.Env = append(cmd.Env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "KEYS_OUT="+out)
	cmd.Env = append(cmd.Env, env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	if b, rerr := os.ReadFile(out); rerr == nil {
		s := string(b)
		keys = &s
	}
	return o.String(), e.String(), keys, err
}

// TestUIE2EGivesTheAPIServiceKeys (owner decision 2026-12-11): the API scripts/ui-e2e.sh starts, which the generated
// CI's end-to-end step runs, gets a throwaway SERVICE_KEYS with a key of each class api/acl/roles.yaml declares, read
// at run time; no key is printed. Without classes serve gets no SERVICE_KEYS, as before. A SERVICE_KEYS in the
// environment wins. A role set the read refuses stops the script before serve.
func TestUIE2EGivesTheAPIServiceKeys(t *testing.T) {
	for name, config := range map[string]string{
		"local":         uiConfig,
		"local and sso": strings.Replace(uiConfig, "identity: [local]", "identity: [local, sso]", 1),
		"audit hashed":  uiConfig + "audit: {usernames: hashed}\n",
	} {
		t.Run(name, func(t *testing.T) {
			classes := "SERVICE_CLASSES=" + strings.Join(keyedClasses, " ")
			stdout, stderr, keys, err := runE2E(t, config, classes)
			if err != nil {
				t.Fatalf("ui-e2e: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
			}
			if keys == nil {
				t.Fatal("with service_classes serve got no SERVICE_KEYS")
			}
			for _, key := range checkServiceKeys(t, *keys) {
				if strings.Contains(stdout+stderr, key) {
					t.Error("ui-e2e printed a service key")
				}
			}

			stdout, stderr, keys, err = runE2E(t, config)
			if err != nil {
				t.Fatalf("without classes: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
			}
			if keys != nil {
				t.Errorf("without service_classes serve got SERVICE_KEYS")
			}

			own := `{"mine":{"key":"tenant-service-key-0123456789abcdef","class":"app"}}`
			stdout, stderr, keys, err = runE2E(t, config, classes, "SERVICE_KEYS="+own)
			if err != nil {
				t.Fatalf("with SERVICE_KEYS set: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
			}
			if keys == nil || *keys != own {
				t.Errorf("with SERVICE_KEYS in the environment serve got another")
			}

			_, stderr, keys, err = runE2E(t, config, classes, "ROLES_FAIL=1")
			if err == nil || keys != nil || !strings.Contains(stderr, "service classes") {
				t.Errorf("a role set the read refuses: err %v, serve started %t, stderr %q; want a stop before serve", err, keys != nil, stderr)
			}
		})
	}
}

// TestUIE2EGivesTheAPISmokeEnv (Phase 5b, Task 6): the API scripts/ui-e2e.sh starts gets the tenant's own settings
// from scripts/smoke-contract.sh's SMOKE_ENV, as the smoke's API does, so a tenant whose serve needs a setting of its own
// runs its end-to-end tests; a setting in the environment wins, a SERVICE_KEYS entry is used instead of the throwaway
// keys, an entry that is not NAME=value stops the script before serve, and no value is printed.
func TestUIE2EGivesTheAPISmokeEnv(t *testing.T) {
	classes := "SERVICE_CLASSES=" + strings.Join(keyedClasses, " ")
	contract := "SMOKE_ENV=(TENANT_CONFIG='{\"apps\": [\"a b\"]}' PLAIN=tenant-plain-value)\n"
	envOf := func(t *testing.T, contract string, env ...string) (map[string]string, string, error) {
		t.Helper()
		out := filepath.Join(t.TempDir(), "env")
		stdout, stderr, _, err := runE2EWith(t, uiConfig, contract, append(env, classes, "ENV_OUT="+out)...)
		b, _ := os.ReadFile(out)
		got := map[string]string{}
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				got[k] = v
			}
		}
		return got, stdout + stderr, err
	}

	got, printed, err := envOf(t, contract)
	if err != nil {
		t.Fatalf("ui-e2e: %v\n%s", err, printed)
	}
	if got["TENANT_CONFIG"] != `{"apps": ["a b"]}` || got["PLAIN"] != "tenant-plain-value" {
		t.Errorf("serve got TENANT_CONFIG %q and PLAIN %q, want SMOKE_ENV's", got["TENANT_CONFIG"], got["PLAIN"])
	}
	if strings.Contains(printed, "tenant-plain-value") || strings.Contains(printed, `"apps"`) {
		t.Error("ui-e2e printed a SMOKE_ENV value")
	}

	if got, printed, err = envOf(t, contract, "PLAIN=from-the-environment"); err != nil {
		t.Fatalf("with PLAIN set: %v\n%s", err, printed)
	}
	if got["PLAIN"] != "from-the-environment" {
		t.Errorf("with PLAIN in the environment serve got %q, want the environment's", got["PLAIN"])
	}

	own := `{"mine":{"key":"tenant-service-key-0123456789abcdef","class":"app"}}`
	if got, printed, err = envOf(t, "SMOKE_ENV=('SERVICE_KEYS="+own+"')\n"); err != nil {
		t.Fatalf("with SERVICE_KEYS in SMOKE_ENV: %v\n%s", err, printed)
	}
	if got["SERVICE_KEYS"] != own {
		t.Errorf("with SERVICE_KEYS in SMOKE_ENV serve got %q, want SMOKE_ENV's", got["SERVICE_KEYS"])
	}

	got, printed, err = envOf(t, "SMOKE_ENV=(not-a-setting)\n")
	if err == nil || len(got) != 0 || !strings.Contains(printed, "not NAME=value") {
		t.Errorf("an entry that is not NAME=value: err %v, serve started %t, output %q; want a stop before serve", err, len(got) != 0, printed)
	}
}

// namedServices parses raw, a SERVICE_KEYS serve accepts for keyedClasses, into name → class, checking every key has
// 32 or more characters and is its own.
func namedServices(t *testing.T, raw string) map[string]string {
	t.Helper()
	var classes strings.Builder
	for _, c := range keyedClasses {
		classes.WriteString("  " + c + ": [item:read]\n")
	}
	roles, err := acl.LoadRoles(fstest.MapFS{"roles.yaml": {Data: []byte("roles:\n  admin: [item:read]\nservice_classes:\n" + classes.String())}}, "roles.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rpc.ParseServiceKeys(raw, roles); err != nil {
		t.Fatalf("serve would refuse the generated SERVICE_KEYS: %v", err)
	}
	var entries map[string]struct{ Key, Class string }
	if err := json.Unmarshal([]byte(raw), &entries); err != nil {
		t.Fatal(err)
	}
	out, seen := map[string]string{}, map[string]bool{}
	for name, e := range entries {
		out[name] = e.Class
		if len(e.Key) < 32 || seen[e.Key] {
			t.Errorf("service %s has a key of %d characters or another service's key", name, len(e.Key))
		}
		seen[e.Key] = true
	}
	return out
}

// badServiceEntries are SMOKE_SERVICES entries the scripts refuse: no class, a name that is not a service name, a class
// roles.yaml does not declare, a class's own name, and a name given twice.
var badServiceEntries = map[string]string{
	"no class":       "SMOKE_SERVICES=(ops)\n",
	"bad name":       "SMOKE_SERVICES=(Ops:app)\n",
	"unknown class":  "SMOKE_SERVICES=(ops:relay)\n",
	"a class's name": "SMOKE_SERVICES=(app:smtp-relay)\n",
	"twice":          "SMOKE_SERVICES=(ops:app ops:smtp-relay)\n",
}

// TestUIE2EGivesTheAPINamedServices (Phase 5b, Task 8): scripts/smoke-contract.sh's SMOKE_SERVICES (name:class) adds a
// throwaway key under each name, of its class, next to the one per class, for a serve that needs a service by name;
// no key is printed, and an entry that is not name:class of a declared class, or names a service twice, stops the
// script before serve.
func TestUIE2EGivesTheAPINamedServices(t *testing.T) {
	classes := "SERVICE_CLASSES=" + strings.Join(keyedClasses, " ")
	stdout, stderr, keys, err := runE2EWith(t, uiConfig, "SMOKE_SERVICES=(ops:app relay.1:smtp-relay)\n", classes)
	if err != nil {
		t.Fatalf("ui-e2e: %v\nstdout:\n%s\nstderr:\n%s", err, stdout, stderr)
	}
	if keys == nil {
		t.Fatal("serve got no SERVICE_KEYS")
	}
	want := map[string]string{"app": "app", "smtp-relay": "smtp-relay", "ops": "app", "relay.1": "smtp-relay"}
	if got := namedServices(t, *keys); !maps.Equal(got, want) {
		t.Errorf("SERVICE_KEYS services %v, want %v", got, want)
	}
	if strings.Contains(stdout+stderr, `"key"`) {
		t.Error("ui-e2e printed a service key")
	}
	for name, contract := range badServiceEntries {
		_, stderr, keys, err := runE2EWith(t, uiConfig, contract, classes)
		if err == nil || keys != nil || !strings.Contains(stderr, "SMOKE_SERVICES") {
			t.Errorf("%s: err %v, serve started %t, stderr %q; want a stop before serve", name, err, keys != nil, stderr)
		}
	}
}

// TestSmokeGivesTheAPINamedServices (Phase 5b, Task 8): the smoke's serve runs get SMOKE_SERVICES' named keys too, and
// a bad entry stops the smoke before any container.
func TestSmokeGivesTheAPINamedServices(t *testing.T) {
	classes := "SERVICE_CLASSES=" + strings.Join(keyedClasses, " ")
	stdout, stderr, log, err := runSmoke(t, baseConfig, []byte(otherContract+"SMOKE_SERVICES=(ops:app)\n"), classes)
	if err != nil {
		t.Fatalf("smoke: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
	}
	runs := servingRuns(log)
	if len(runs) == 0 {
		t.Fatalf("no docker run starts serve:\n%s", log)
	}
	for _, run := range runs {
		values := envValues(run, "SERVICE_KEYS")
		if len(values) != 1 {
			t.Fatalf("a run that starts serve passes SERVICE_KEYS %d times, want once:\n  %s", len(values), run)
		}
		want := map[string]string{"app": "app", "smtp-relay": "smtp-relay", "ops": "app"}
		if got := namedServices(t, values[0]); !maps.Equal(got, want) {
			t.Errorf("SERVICE_KEYS services %v, want %v", got, want)
		}
	}
	if strings.Contains(stdout+stderr, `"key"`) {
		t.Error("the smoke printed a service key")
	}
	for name, entry := range badServiceEntries {
		_, stderr, log, err := runSmoke(t, baseConfig, []byte(otherContract+entry), classes)
		if err == nil || len(servingRuns(log)) != 0 || !strings.Contains(stderr, "SMOKE_SERVICES") {
			t.Errorf("%s: err %v, %d serve runs, stderr %q; want a stop before any container", name, err, len(servingRuns(log)), stderr)
		}
	}
}
