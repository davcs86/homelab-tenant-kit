package scaffold

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// smokeStubs stand in for docker, curl and go so that scripts/smoke.sh runs without an image: docker and curl log what
// they are asked, and answer as a healthy tenant does; go answers only go tool tenantkit manifest mem-limit, with
// API_MEM_LIMIT (else 96m, the skeleton's) for api and UI_MEM_LIMIT (else 128m) for ui, or fails with MEM_LIMIT_FAIL,
// and go tool tenantkit roles service-classes, with the words of SERVICE_CLASSES (else none), or fails with
// ROLES_FAIL. The API's port is 18080 and the MCP listener's 18081, the smoke's defaults. A
// refused import names IMPORT_CODE (no_importer, the stub's, by default) on /healthz, IMPORT_MCP_CODE (else the same)
// on the MCP listener's, and IMPORT_LOG_CODE (else the same) in its log line.
var smokeStubs = map[string]string{
	"go": `if [ "$*" = "tool tenantkit roles service-classes" ]; then
  [ -z "${ROLES_FAIL:-}" ] || { echo "roles: api/acl/roles.yaml: service_classes.App: name \"App\" must match" >&2; exit 1; }
  for class in ${SERVICE_CLASSES:-}; do echo "$class"; done
  exit 0
fi
[ "$1 $2 $3 $4" = "tool tenantkit manifest mem-limit" ] || { echo "go stub: unexpected go $*" >&2; exit 2; }
[ -z "${MEM_LIMIT_FAIL:-}" ] || { echo "tenantkit: platform-tenant.yml: services.$5.mem_limit is missing" >&2; exit 1; }
case "$5" in
api) echo "${API_MEM_LIMIT:-96m}" ;;
ui) echo "${UI_MEM_LIMIT:-128m}" ;;
*) exit 1 ;;
esac
`,
	"docker": `echo "docker $*" >>"$LOG"
case "$1" in
inspect)
  case "$3" in
  *Config.User*) echo 10001:10001 ;;
  *State.Running*) echo true ;;
  *OOMKilled*) echo false ;;
  esac ;;
logs)
  echo '{"msg":"listening"}'
  echo "{\"msg\":\"import refused\",\"reason\":\"${IMPORT_LOG_CODE:-${IMPORT_CODE:-no_importer}}\"}" ;;
run)
  case "$*" in
  *"/data:ro"*) echo "/data/reports.db has tables and no tenantkit_schema_version" >&2; exit 1 ;;
  *IMPORT_FROM*) echo import >"$PHASE" ;;
  *" -d "*) echo serve >"$PHASE" ;;
  *)
    args=("$@")
    for i in "${!args[@]}"; do [ "${args[$i]}" = admin ] && break; done
    case "${args[$((i + 1))]}" in
    list) echo "USERNAME ROLES"; cat "$STATE" ;;
    roles) echo "NAME PERMISSIONS"; echo "admin item:read,tenantkit_users:manage" ;;
    create) cat >/dev/null; echo "${args[$((i + 2))]} ${args[$((i + 4))]}" >>"$STATE" ;;
    esac ;;
  esac ;;
esac
`,
	"curl": `out=/dev/stdout w="" data="" url="" auth=""
while [ $# -gt 0 ]; do
  case "$1" in
  -o) out=$2; shift ;;
  -w) w=$2; shift ;;
  -H) case "$2" in "Authorization: Bearer "*) auth=${2#Authorization: Bearer } ;; esac; shift ;;
  -X) shift ;;
  --data-binary) data=$2; shift ;;
  http*) url=$1 ;;
  esac
  shift
done
[ "$data" != @- ] || data=$(cat)
echo "curl ${url#http://127.0.0.1:} ${data}" >>"$LOG"
reply() {
  printf "$2" >"$out"
  [ -z "$w" ] || printf '%s' "$1"
}
phase=$(cat "$PHASE" 2>/dev/null || true)
case "${url#http://127.0.0.1:}" in
*/healthz) case "$phase:$url" in
  import:*:18081/*) reply 503 "{\"status\":\"unavailable\",\"reason\":\"${IMPORT_MCP_CODE:-${IMPORT_CODE:-no_importer}}\"}\n" ;;
  import:*) reply 503 "{\"status\":\"unavailable\",\"reason\":\"${IMPORT_CODE:-no_importer}\"}\n" ;;
  *:18081/*) reply 200 "{\"status\":\"ok\"}${HEALTHZ_END}" ;;
  *) reply 200 '{"status":"ok"}\n' ;;
  esac ;;
*/) reply 404 '' ;;
18080/mcp) reply 404 '' ;;
*/tenantkit.identity.v1.SessionService/SignIn) reply 200 '{"sessionToken":"sess"}' ;;
*/tenantkit.identity.v1.AccessTokenService/CreateToken) reply 200 '{"token":"acc"}' ;;
18081/mcp)
  [ "$auth" = acc ] || { reply 401 ''; exit 0; }
  tool=$(sed 's/.*"name":"\([^"]*\)".*/\1/' <<<"$data")
  case "$data" in
  *smokeUnknown*) reply 200 "{\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"invalid_argument: unknown argument \\\\\"smokeUnknown\\\\\" / Error executing tool ${tool}: INVALID_ARGUMENT: unknown argument \\\\\"smokeUnknown\\\\\"\"}],\"isError\": true}}" ;;
  *) reply 200 '{"result":{"content":[]}}' ;;
  esac ;;
*) reply 200 '{}' ;;
esac
`,
}

// runSmoke runs config's rendered scripts/smoke.sh against the stubs with contract as scripts/smoke-contract.sh (none
// when nil) and env added to its environment, and returns what it printed and the calls it made.
func runSmoke(t *testing.T, config string, contract []byte, env ...string) (stdout, stderr, log string, err error) {
	t.Helper()
	files := rendered(t, config)
	dir := t.TempDir()
	bin, scripts := filepath.Join(dir, "bin"), filepath.Join(dir, "scripts")
	for _, d := range []string{bin, scripts} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range smokeStubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/usr/bin/env bash\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(scripts, "smoke.sh"), files["scripts/smoke.sh"], 0o755); err != nil {
		t.Fatal(err)
	}
	if contract != nil {
		if err := os.WriteFile(filepath.Join(scripts, "smoke-contract.sh"), contract, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	healthzEnd := `\n`
	if strings.Contains(config, "wire: compat") {
		healthzEnd = ""
	}
	logPath := filepath.Join(dir, "log")
	if err := os.WriteFile(filepath.Join(dir, "state"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "scripts/smoke.sh", "smoke-image")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG="+logPath,
		"STATE="+filepath.Join(dir, "state"), "PHASE="+filepath.Join(dir, "phase"), "HEALTHZ_END="+healthzEnd)
	cmd.Env = append(cmd.Env, env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	l, _ := os.ReadFile(logPath)
	return o.String(), e.String(), string(l), err
}

const otherContract = `SMOKE_GUARDED_METHOD=other.v1.OtherService/GetThing
SMOKE_GUARDED_BODY='{"id":"x"}'
SMOKE_MCP_SCOPE=things.read
SMOKE_MCP_TOOL=get_thing
SMOKE_MCP_TOOL_ARGS='{"id":"x"}'
`

// A tenant that replaces the sample service names its own method, scope and tool in scripts/smoke-contract.sh, and
// the kit-owned smoke calls exactly those, on both wires.
func TestSmokeCallsTheTenantsContract(t *testing.T) {
	for name, config := range map[string]string{"connect": mcpConfig, "compat": mcpConfig + "mcp: {wire: compat, server_name: reports}\n"} {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, log, err := runSmoke(t, config, []byte(otherContract))
			if err != nil {
				t.Fatalf("smoke: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
			}
			for _, want := range []string{
				`curl 18080/other.v1.OtherService/GetThing {"id":"x"}`,
				`curl 18080/tenantkit.identity.v1.AccessTokenService/CreateToken {"name":"smoke","scopes":["things.read"],"ttl":"3600s"}`,
				`curl 18081/mcp {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_thing","arguments":{"id":"x"}}}`,
				`curl 18081/mcp {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_thing","arguments":{"id":"x","smokeUnknown":1}}}`,
			} {
				if !strings.Contains(log, want+"\n") {
					t.Errorf("the smoke did not call\n  %s\ncalls:\n%s", want, log)
				}
			}
			for _, sample := range []string{"ListItems", "list_items", "items.read"} {
				if strings.Contains(log, sample) || strings.Contains(stdout, sample) {
					t.Errorf("the smoke still uses the sample's %s:\ncalls:\n%s\nstdout:\n%s", sample, log, stdout)
				}
			}
			for _, want := range []string{"PASS a guarded method accepts the session\n",
				"PASS an access token calls the get_thing tool\n", "PASS the get_thing tool refuses an unknown argument\n"} {
				if !strings.Contains(stdout, want) {
					t.Errorf("stdout lacks %q:\n%s", want, stdout)
				}
			}
		})
	}
}

// A new tenant's contract is the sample's, so its smoke makes the calls and prints the lines it did before the file.
func TestDefaultSmokeContractIsTheSample(t *testing.T) {
	files := rendered(t, mcpConfig)
	contract, ok := files["scripts/smoke-contract.sh"]
	if !ok {
		t.Fatal("scripts/smoke-contract.sh is not rendered")
	}
	for _, want := range []string{`SMOKE_GUARDED_METHOD=reports.v1.ReportsService/ListItems`, `SMOKE_GUARDED_BODY='{}'`,
		`SMOKE_MCP_SCOPE=items.read`, `SMOKE_MCP_TOOL=list_items`, `SMOKE_MCP_TOOL_ARGS='{}'`, `SMOKE_ENV=()`} {
		if !bytes.Contains(contract, []byte("\n"+want+"\n")) {
			t.Errorf("the default contract lacks %s:\n%s", want, contract)
		}
	}
	stdout, stderr, log, err := runSmoke(t, mcpConfig, contract)
	if err != nil {
		t.Fatalf("smoke: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
	}
	for _, want := range []string{
		`curl 18080/reports.v1.ReportsService/ListItems {}`,
		`curl 18080/tenantkit.identity.v1.AccessTokenService/CreateToken {"name":"smoke","scopes":["items.read"],"ttl":"3600s"}`,
		`curl 18081/mcp {"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_items","arguments":{}}}`,
		`curl 18081/mcp {"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_items","arguments":{"smokeUnknown":1}}}`,
	} {
		if !strings.Contains(log, want+"\n") {
			t.Errorf("the smoke did not call\n  %s\ncalls:\n%s", want, log)
		}
	}
	for _, want := range []string{"PASS a guarded method accepts the session\n",
		"PASS an access token calls the list_items tool\n", "PASS the list_items tool refuses an unknown argument\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout lacks %q:\n%s", want, stdout)
		}
	}
}

// Without the contract, or with a variable left empty, the smoke stops before it starts anything and names the gap.
func TestSmokeNeedsTheContract(t *testing.T) {
	for _, c := range []struct {
		name     string
		contract []byte
		want     string
	}{
		{"missing", nil, "scripts/smoke-contract.sh is missing"},
		{"empty tool", []byte(strings.Replace(otherContract, "SMOKE_MCP_TOOL=get_thing", "SMOKE_MCP_TOOL=", 1)), "SMOKE_MCP_TOOL is empty"},
		{"arguments not an object", []byte(strings.Replace(otherContract, `SMOKE_MCP_TOOL_ARGS='{"id":"x"}'`, `SMOKE_MCP_TOOL_ARGS='[]'`, 1)), "SMOKE_MCP_TOOL_ARGS"},
	} {
		t.Run(c.name, func(t *testing.T) {
			stdout, stderr, log, err := runSmoke(t, mcpConfig, c.contract)
			if err == nil || !strings.Contains(stderr, c.want) {
				t.Fatalf("err %v, stderr %q, want one containing %q", err, stderr, c.want)
			}
			if log != "" || stdout != "" {
				t.Fatalf("the smoke ran before refusing:\ncalls:\n%s\nstdout:\n%s", log, stdout)
			}
		})
	}
}

// scripts/smoke-contract.sh is the tenant's: upgrade leaves an edited one alone, and writes the sample's only where it
// is absent, as in a tenant generated before the file existed.
func TestUpgradeKeepsTheSmokeContract(t *testing.T) {
	dir := newRepo(t, mcpConfig)
	p := filepath.Join(dir, "scripts", "smoke-contract.sh")
	sample, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(otherContract), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v0.0.1"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || string(b) != otherContract {
		t.Fatalf("upgrade changed the tenant's contract: %q, %v", b, err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := Upgrade(context.Background(), dir, "v0.0.2"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p); err != nil || !bytes.Equal(b, sample) {
		t.Fatalf("upgrade did not write the sample's contract where none was: %q, %v", b, err)
	}
	if problems, err := Check(dir); err != nil || len(problems) > 0 {
		t.Fatalf("after upgrade: problems %v, err %v", problems, err)
	}
}

// The contract's SMOKE_ENV reaches every docker run of the API image as -e NAME=value pairs: the legacy-data and
// import runs, serve and every admin call. A contract written before SMOKE_ENV existed still runs with none.
func TestSmokePassesTheTenantsEnvironment(t *testing.T) {
	configs := map[string]string{
		"api":      baseConfig,
		"mcp":      mcpConfig,
		"compat":   mcpConfig + "mcp: {wire: compat, server_name: reports}\n",
		"postgres": strings.Replace(mcpConfig, "store: sqlite", "store: postgres", 1),
	}
	for name, config := range configs {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, log, err := runSmoke(t, config, []byte(otherContract+"SMOKE_ENV=(FOO=bar \"SPACED=a b\")\n"))
			if err != nil {
				t.Fatalf("smoke: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, stdout, stderr, log)
			}
			runs := 0
			for _, line := range strings.Split(log, "\n") {
				if !strings.HasPrefix(line, "docker run ") || !strings.Contains(line, " smoke-image") {
					continue
				}
				runs++
				if !strings.Contains(line, " -e FOO=bar -e SPACED=a b smoke-image") {
					t.Errorf("a docker run of the API image lacks the tenant's environment:\n  %s", line)
				}
			}
			// serve and the admin calls; with sqlite, also the legacy-data and import runs.
			if runs < 4 {
				t.Errorf("%d docker runs of the API image:\n%s", runs, log)
			}
			old, oldErr, oldLog, err := runSmoke(t, config, []byte(otherContract))
			if err != nil {
				t.Fatalf("a contract without SMOKE_ENV: %v\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", err, old, oldErr, oldLog)
			}
			if strings.Contains(oldLog, "FOO=bar") {
				t.Errorf("without SMOKE_ENV the runs still carry FOO:\n%s", oldLog)
			}
		})
	}
	// The stubs stand in for neither the test directory nor a provider's sign-in: in every covering configuration,
	// LDAP and SSO included, each docker run of the image names the tenant's environment.
	for name, config := range coveringSet(t) {
		smoke := string(rendered(t, string(config))["scripts/smoke.sh"])
		for _, cmd := range strings.Split(strings.ReplaceAll(smoke, "\\\n", " "), "\n") {
			if strings.Contains(cmd, "docker run") && strings.Contains(cmd, `"$IMAGE"`) && !strings.Contains(cmd, `"${TENANT_ENV[@]}" "$IMAGE"`) {
				t.Errorf("%s: a docker run of the API image without the tenant's environment:\n  %s", name, cmd)
			}
		}
	}
}

// An entry of SMOKE_ENV that is not NAME=value stops the smoke before anything starts, without printing the entry.
func TestSmokeRefusesAMalformedEnvironment(t *testing.T) {
	for _, entry := range []string{"s3cret", "=s3cret", "1FOO=s3cret", "FO-O=s3cret"} {
		stdout, stderr, log, err := runSmoke(t, mcpConfig, []byte(otherContract+"SMOKE_ENV=(OK=1 '"+entry+"')\n"))
		if err == nil || !strings.Contains(stderr, "SMOKE_ENV") || strings.Contains(stderr, "s3cret") {
			t.Errorf("%q: err %v, stderr %q; want a refusal naming SMOKE_ENV, not the entry", entry, err, stderr)
		}
		if log != "" || stdout != "" {
			t.Errorf("%q: the smoke ran before refusing:\ncalls:\n%s\nstdout:\n%s", entry, log, stdout)
		}
	}
}

// The import step accepts the stub's no_importer and a real importer's source_unknown, for a file no importer knows,
// when every kit listener's /healthz and the one refusal log line name the same code; any other code, listeners naming
// different codes, or a log line naming another code than /healthz, fails it.
func TestSmokeImportAcceptsARealImporter(t *testing.T) {
	const pass = "PASS an import of a source the importer does not know refuses and serves only /healthz\n"
	for _, code := range []string{"no_importer", "source_unknown"} {
		for name, config := range map[string]string{"api": baseConfig, "mcp": mcpConfig} {
			stdout, stderr, log, err := runSmoke(t, config, []byte(otherContract), "IMPORT_CODE="+code)
			if err != nil || !strings.Contains(stdout, pass) {
				t.Errorf("%s, %s: err %v, want %q\nstdout:\n%s\nstderr:\n%s\ncalls:\n%s", code, name, err, pass, stdout, stderr, log)
			}
		}
	}
	for _, c := range []struct{ healthz, mcp, logged string }{
		{"check_failed", "check_failed", "check_failed"},
		{"source_unknown", "no_importer", "source_unknown"},
		{"no_importer", "no_importer", "source_unknown"},
		{"source_unknown", "source_unknown", "no_importer"},
	} {
		stdout, stderr, _, err := runSmoke(t, mcpConfig, []byte(otherContract),
			"IMPORT_CODE="+c.healthz, "IMPORT_MCP_CODE="+c.mcp, "IMPORT_LOG_CODE="+c.logged)
		if err == nil || !strings.Contains(stderr, "FAIL import") || strings.Contains(stdout, pass) {
			t.Errorf("/healthz %s and %s, log %s: err %v, want the import step to fail\nstdout:\n%s\nstderr:\n%s",
				c.healthz, c.mcp, c.logged, err, stdout, stderr)
		}
	}
}
