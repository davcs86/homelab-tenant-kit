#!/usr/bin/env bash
# shellcheck disable=SC2016 # the fakes' and the expected texts are literal
# Exercises go-mod-download.sh against a fake go and a fake sleep: a download that fails twice then passes is retried
# and verified, one that fails four times fails with its last error, a verify failure is never retried, and the script
# leaves every checksum setting as it found it.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/go-mod-download.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin" "$WORK/a" "$WORK/b"
export CALLS="$WORK/calls" COUNTS="$WORK/counts"

# The fake go: `go -C <dir> mod download` fails FAKE_FAILS times in each directory, then passes; `go -C <dir> mod
# verify` passes unless FAKE_VERIFY_FAILS is set. Each call is recorded with the checksum settings it saw.
cat >"$WORK/bin/go" <<'FAKE'
#!/usr/bin/env bash
[ "$1" = -C ] || { echo "fake go: want -C <dir>, got: $*" >&2; exit 3; }
dir="$(basename "$2")"
shift 2
echo "go $* in $dir; GOFLAGS=${GOFLAGS-unset} GONOSUMDB=${GONOSUMDB-unset} GONOSUMCHECK=${GONOSUMCHECK-unset} GOSUMDB=${GOSUMDB-unset} GOPROXY=${GOPROXY-unset}" >>"$CALLS"
case "$*" in
  "mod download")
    n=$(($(cat "$COUNTS/$dir" 2>/dev/null || echo 0) + 1))
    echo "$n" >"$COUNTS/$dir"
    if [ "$n" -le "${FAKE_FAILS:-0}" ]; then
      echo "go: verifying module: example.com/m@v1.0.0: reading https://sum.golang.org/tile/8/0/x001: stream error: stream ID $n; INTERNAL_ERROR" >&2
      exit 1
    fi ;;
  "mod verify")
    if [ -n "${FAKE_VERIFY_FAILS:-}" ]; then echo "example.com/m v1.0.0: dir has been modified" >&2; exit 1; fi
    echo "all modules verified" ;;
  *) echo "fake go: unexpected: $*" >&2; exit 3 ;;
esac
FAKE
cat >"$WORK/bin/sleep" <<'FAKE'
#!/usr/bin/env bash
echo "sleep $*" >>"$CALLS"
FAKE
chmod +x "$WORK/bin/go" "$WORK/bin/sleep"

# run <want-exit> [env...] -- <args...>: the script's exit must be want-exit; its output is in $WORK/out.
run() {
  local want="$1" code=0 envs=()
  shift
  while [ "$1" != -- ]; do envs+=("$1"); shift; done
  shift
  : >"$CALLS"
  rm -rf "$COUNTS"
  mkdir "$COUNTS"
  # The runs start with no checksum setting of the caller's, so the fake go sees only what the script sets.
  env -u GOFLAGS -u GONOSUMDB -u GONOSUMCHECK -u GOSUMDB -u GOPROXY PATH="$WORK/bin:$PATH" "${envs[@]}" \
    "$BASH" "$SCRIPT" "$@" >"$WORK/out" 2>&1 || code=$?
  [ "$code" -eq "$want" ] || { echo "FAIL exit $code, want $want:" >&2; cat "$WORK/out" "$CALLS" >&2; exit 1; }
}
calls() { grep -c -- "^$1" "$CALLS" || true; }
check() {
  local name="$1"
  shift
  "$@" || { echo "FAIL $name" >&2; cat "$WORK/out" "$CALLS" >&2; exit 1; }
  echo "PASS $name"
}

run 0 FAKE_FAILS=2 GO_MOD_DOWNLOAD_WAITS=0,0,0 -- "$WORK/a"
check "a download that fails twice is tried a third time and passes" test "$(calls 'go mod download in a')" = 3
check "after two waits" test "$(calls 'sleep ')" = 2
check "the waits are GO_MOD_DOWNLOAD_WAITS's" test "$(grep '^sleep ' "$CALLS" | paste -sd ' ')" = "sleep 0 sleep 0"
check "then the module cache is verified, once" test "$(calls 'go mod verify in a')" = 1
check "each failure is shown" test "$(grep -c 'INTERNAL_ERROR' "$WORK/out")" = 2

run 0 FAKE_FAILS=3 -- "$WORK/a"
check "the default waits are 5, 15 and 45 seconds" test "$(grep '^sleep ' "$CALLS" | paste -sd ' ')" = "sleep 5 sleep 15 sleep 45"
check "and the fourth attempt may pass" test "$(calls 'go mod download in a')$(calls 'go mod verify in a')" = 41

run 1 FAKE_FAILS=4 GO_MOD_DOWNLOAD_WAITS=0,0,0 -- "$WORK/a"
check "a download that fails four times is not tried a fifth time" test "$(calls 'go mod download in a')" = 4
check "and nothing is verified" test "$(calls 'go mod verify')" = 0
check "and it fails with the last error" eval 'tail -n 2 "$WORK/out" | grep -q "stream ID 4; INTERNAL_ERROR"'

run 0 GO_MOD_DOWNLOAD_WAITS=0,0,0 -- "$WORK/a" "$WORK/b"
check "each module directory is downloaded and verified" test "$(calls 'go mod download in a')$(calls 'go mod verify in a')$(calls 'go mod download in b')$(calls 'go mod verify in b')" = 1111
check "with no wait when nothing fails" test "$(calls 'sleep ')" = 0

run 1 FAKE_FAILS=4 GO_MOD_DOWNLOAD_WAITS=0,0,0 -- "$WORK/a" "$WORK/b"
check "a module that cannot be downloaded stops the rest" test "$(calls 'go mod download in b')" = 0

run 1 FAKE_VERIFY_FAILS=1 GO_MOD_DOWNLOAD_WAITS=0,0,0 -- "$WORK/a"
check "a verify failure is not retried" test "$(calls 'go mod verify in a')$(calls 'sleep ')" = 10
check "and is shown" grep -q 'dir has been modified' "$WORK/out"

run 0 FAKE_FAILS=2 GO_MOD_DOWNLOAD_WAITS=0,0,0 -- "$WORK/a"
check "no call changes a checksum setting" eval '[ "$(grep -c "GOFLAGS=unset GONOSUMDB=unset GONOSUMCHECK=unset GOSUMDB=unset GOPROXY=unset$" "$CALLS")" = 4 ]'
run 0 FAKE_FAILS=1 GO_MOD_DOWNLOAD_WAITS=0,0,0 GOSUMDB=sum.golang.org GOPROXY=https://proxy.golang.org -- "$WORK/a"
check "and the caller's are passed through as they are" \
  eval '[ "$(grep -c "GOSUMDB=sum.golang.org GOPROXY=https://proxy.golang.org$" "$CALLS")" = 3 ]'

run 2 --
check "no module directory is a usage error" grep -q usage "$WORK/out"
run 2 GO_MOD_DOWNLOAD_WAITS=0,0 -- "$WORK/a"
check "waits that are not three whole seconds are a usage error" test "$(calls 'go ')" = 0
run 2 GO_MOD_DOWNLOAD_WAITS=0,x,0 -- "$WORK/a"
check "nor are waits that are not numbers" test "$(calls 'go ')" = 0
