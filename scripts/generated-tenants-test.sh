#!/usr/bin/env bash
# shellcheck disable=SC2016 # the fakes' and the expected texts are literal
# Exercises generated-tenants.sh's decisions with its steps replaced and a fake docker and go: what runs for which
# configuration, the tenant's retried module download before its Go steps, what a failure, a timeout or a container
# left running does, which role sets a tenant's UI runs under, and what the summary says.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/generated-tenants.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin" "$WORK/configs"
export CALLS="$WORK/calls" FAKE_CONTAINERS="$WORK/containers"

cat >"$WORK/bin/docker" <<'FAKE'
#!/usr/bin/env bash
case "$1" in
  ps) cat "$FAKE_CONTAINERS" 2>/dev/null || true ;;
  rm) shift 2; echo "docker rm $*" >>"$CALLS"; : >"$FAKE_CONTAINERS" ;;
esac
FAKE
# The fake go records a tenant's module commands as "go <args> <tenant>"; a tenant whose "does:" is modfail fails
# every `go mod download`, as a proxy that keeps resetting its streams would.
cat >"$WORK/bin/go" <<'FAKE'
#!/usr/bin/env bash
[ "${1:-}" = -C ] && [ -f "$2/tenantkit.yaml" ] || exit 0
name="$(sed -n 's/^name: //p' "$2/tenantkit.yaml")"
echo "go ${*:3} $name" >>"$CALLS"
if [ "${*:3}" = "mod download" ] && grep -q '^# does: modfail$' "$2/tenantkit.yaml"; then
  echo "stream error: stream ID 1; INTERNAL_ERROR" >&2
  exit 1
fi
FAKE
chmod +x "$WORK/bin/docker" "$WORK/bin/go"

# A tenant is its configuration's "files:" line, one word per file; "does:" says what its code steps do.
cat >"$WORK/hooks.sh" <<'HOOKS'
batch_setup() { :; }
generate() {
  local f
  mkdir -p "$2"
  cp "$1" "$2/tenantkit.yaml"
  for f in $(sed -n 's/^# files: //p' "$1"); do mkdir -p "$2/$(dirname "$f")"; echo "$f" >"$2/$f"; done
}
steps_always() {
  echo "always $(sed -n 's/^name: //p' tenantkit.yaml)" >>"$CALLS"
  [ ! -f ui/slot.ts ] || echo "overlaid $(sed -n 's/^name: //p' tenantkit.yaml)" >>"$CALLS"
}
steps_code() {
  local name does
  name="$(sed -n 's/^name: //p' tenantkit.yaml)"
  does="$(sed -n 's/^# does: //p' tenantkit.yaml)"
  echo "code $name" >>"$CALLS"
  case "$does" in
    fail) echo "boom"; return 1 ;;
    hang) sleep 30 ;;
    leak) echo "container-of-$name" >>"$FAKE_CONTAINERS" ;;
  esac
}
steps_ui() { echo "ui $(sed -n 's/^name: //p' tenantkit.yaml) checked=${1:-} $2" >>"$CALLS"; }
steps_ui_only() { echo "ui-only $(sed -n 's/^name: //p' tenantkit.yaml)" >>"$CALLS"; }
HOOKS

# config <name> <files> [does] [exposure]: writes a configuration and prints its path.
config() {
  printf 'name: %s\nexposure: %s\nidentity: [local]\n# files: %s\n# does: %s\n' "$1" "${4:-private}" "$2" "${3:-}" >"$WORK/configs/$1.yaml"
  echo "$WORK/configs/$1.yaml"
}

# run <want-exit> <configs...>: the script's exit must be want-exit; its output is in $WORK/out.
run() {
  local want="$1" code=0
  shift
  : >"$CALLS"
  : >"$FAKE_CONTAINERS"
  rm -f "$WORK/summary.md"
  echo service >"$FAKE_CONTAINERS"
  env PATH="$WORK/bin:$PATH" GENERATED_TENANTS_HOOKS="${HOOKS:-$WORK/hooks.sh}" GENERATED_TENANT_TIMEOUT=2s GO_MOD_DOWNLOAD_WAITS=0,0,0 \
    GITHUB_STEP_SUMMARY="$WORK/summary.md" GITHUB_SHA=1 "$BASH" "$SCRIPT" "$WORK/run" "$@" >"$WORK/out" 2>&1 || code=$?
  [ "$code" -eq "$want" ] || { echo "FAIL exit $code, want $want:" >&2; cat "$WORK/out" >&2; exit 1; }
}
calls() { grep -c -x -- "$1" "$CALLS" || true; }
check() {
  local name="$1"
  shift
  "$@" || { echo "FAIL $name" >&2; cat "$WORK/out" "$CALLS" >&2; exit 1; }
  echo "PASS $name"
}
row() { grep -q -- "^| $1 | .* | $2 | [0-9]* |\$" "$WORK/summary.md"; }

run 0 "$(config a api/a.go)" "$(config b api/b.go)"
check "two tenants pass, each with every step" test "$(calls 'code a')$(calls 'code b')$(calls 'always a')$(calls 'always b')" = 1111
check "each has a passed row" eval 'row a passed && row b passed'
check "each tenant's modules are downloaded and verified" test "$(calls 'go mod download a')$(calls 'go mod verify a')$(calls 'go mod download b')$(calls 'go mod verify b')" = 1111
check "before its first Go step" eval '[ "$(grep -n -x "go mod verify a" "$CALLS" | cut -d: -f1)" -lt "$(grep -n -x "always a" "$CALLS" | cut -d: -f1)" ]'
check "the work directory keeps no tenant and no passing log" eval '[ ! -e "$WORK/run/tenant" ] && [ -z "$(ls "$WORK/run/state/logs")" ]'

run 1 "$(config a api/a.go)" "$(config b api/b.go fail)" "$(config c api/c.go)"
check "a failing tenant does not stop the next, and fails the run" test "$(calls 'code c')" = 1
check "its row says failed and comes first" eval 'row b failed && [ "$(sed -n 5p "$WORK/summary.md" | cut -d" " -f2)" = b ]'
check "its log is kept" grep -q boom "$WORK/run/state/logs/b.log"

run 1 "$(config a api/a.go modfail)" "$(config b api/b.go)"
check "a tenant whose modules cannot be downloaded fails after four tries, before its Go steps" \
  eval 'row a failed && [ "$(calls "go mod download a")$(calls "always a")$(calls "code a")" = 400 ]'
check "and the next runs" eval 'row b passed && [ "$(calls "code b")" = 1 ]'

run 0 "$(config a 'api/x.go ui/page')" "$(config b 'api/x.go ui/page' '' public)"
check "the same files under another exposure skip the code steps" test "$(calls 'code a')$(calls 'code b')$(calls 'ui b checked= all')" = 100
check "but run the steps every tenant runs" test "$(calls 'always b')$(calls 'go mod download b')" = 11
check "and say whose code it is" row b "same code as a"

run 1 "$(config a api/x.go fail)" "$(config b api/x.go fail public)"
check "code that failed is not reused: its twin runs in full" test "$(calls 'code b')" = 1

printf 'name: c\nexposure: private\nidentity: [sso]\n# files: api/x.go\n# does: \n' >"$WORK/configs/c.yaml"
run 0 "$(config a api/x.go)" "$WORK/configs/c.yaml"
check "another identity line is another key" test "$(calls 'code c')" = 1

run 0 "$(config a 'api/a.go ui/page')" "$(config b 'api/b.go ui/page')" "$(config c 'api/c.go ui/other')"
check "the UI-only steps run once per ui/ tree" test "$(calls 'ui-only a')$(calls 'ui-only b')$(calls 'ui-only c')" = 101
check "the role sets still run for each, the later one already checked" test "$(calls 'ui a checked= all')$(calls 'ui b checked=1 all')$(calls 'ui c checked= all')" = 111

GENERATED_TENANTS_ROLE_SETS=generated run 0 "$(config a 'api/a.go ui/page')" "$(config b 'api/b.go')"
check "GENERATED_TENANTS_ROLE_SETS=generated runs a tenant's UI under the generated role set only" test "$(calls 'ui a checked= generated')" = 1
code=0
env PATH="$WORK/bin:$PATH" GENERATED_TENANTS_HOOKS="$WORK/hooks.sh" GENERATED_TENANTS_ROLE_SETS=some "$BASH" "$SCRIPT" "$WORK/run" "$(config a api/a.go)" >"$WORK/out" 2>&1 || code=$?
check "another GENERATED_TENANTS_ROLE_SETS is a usage error" eval '[ "$code" -eq 2 ] && grep -q "is all or generated, not some" "$WORK/out"'

# --indices: a fake tenantkit lists three documents with one ui/ tree, of which #1 alone runs every role set.
cat >"$WORK/tenantkit" <<'FAKE'
#!/usr/bin/env bash
case "$*" in
  "cross-product role-sets") echo 1; echo 11 ;;
  "cross-product get "*) printf 'name: t%s\nexposure: private\nidentity: [local]\n# files: api/%s.go ui/page\n# does: \n' "$3" "$3" ;;
  *) exit 2 ;;
esac
FAKE
chmod +x "$WORK/tenantkit"
{
  cat "$WORK/hooks.sh"
  echo "batch_setup() { cp '$WORK/tenantkit' \"\$STATE/bin/tenantkit\"; }"
} >"$WORK/hooks-indices.sh"
HOOKS="$WORK/hooks-indices.sh" run 0 --indices 0 2
check "of a range, only the indices tenantkit cross-product role-sets lists run every role set" \
  test "$(calls 'ui t0 checked= generated')$(calls 'ui t1 checked=1 all')$(calls 'ui t2 checked=1 generated')" = 111
check "each index has its row" eval 'row "#0" passed && row "#1" passed && row "#2" passed'

run 1 "$(config a api/a.go hang)" "$(config b api/b.go)"
check "a tenant past the timeout fails and the next runs" eval 'row a failed && row b passed'
check "its log says so" grep -q "timed out" "$WORK/run/state/logs/a.log"

run 1 "$(config a api/a.go leak)" "$(config b api/b.go)"
check "a container left running fails its tenant and is removed" eval 'row a failed && row b passed && [ "$(calls "docker rm container-of-a")" = 1 ]'
check "a container that ran before is not touched" eval '! grep -q "docker rm.*service" "$CALLS"'

mkdir -p "$WORK/overlays/o/ui" "$WORK/overlays/k"
echo slot >"$WORK/overlays/o/ui/slot.ts"
echo "name: k" >"$WORK/overlays/k/tenantkit.yaml"
export GENERATED_TENANTS_OVERLAYS="$WORK/overlays"
run 1 "$(config o api/o.go)" "$(config k api/k.go)" "$(config a api/a.go)"
check "a configuration's overlay is laid over its tenant before its steps" test "$(calls 'overlaid o')$(calls 'overlaid a')" = 10
check "an overlay holding a kit-owned path fails its tenant" eval 'row k failed && grep -q "which the kit owns" "$WORK/run/state/logs/k.log"'
check "and the next runs" row a passed
unset GENERATED_TENANTS_OVERLAYS

code=0
"$BASH" "$SCRIPT" "$WORK/run" >/dev/null 2>&1 || code=$?
check "no configuration is a usage error" test "$code" -eq 2
code=0
env PATH="$WORK/bin:$PATH" GENERATED_TENANTS_HOOKS="$WORK/hooks.sh" "$BASH" "$SCRIPT" "$WORK/run" --indices 3 1 >/dev/null 2>&1 || code=$?
check "a range that runs backwards is a usage error" test "$code" -eq 2
