#!/usr/bin/env bash
# shellcheck disable=SC2034,SC2016 # code is read by check's eval; the fakes' and the expected texts are literal
# scripts/retry-on-go-network.sh's decisions, with fake commands: which failures it retries, how often, and what it
# cleans between attempts. A checksum mismatch and any other failure are never retried.
set -euo pipefail
KIT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$KIT/scripts/retry-on-go-network.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
fails=0
check() { if eval "$2"; then echo "PASS $1"; else echo "FAIL $1"; fails=$((fails + 1)); fi; }

# fake <name> <failures> <message>: a command that writes into $WORK/dir (refusing if it already exists, as
# `tenantkit new` does), prints <message> to stderr and fails <failures> times, then succeeds.
fake() {
  cat >"$WORK/$1" <<FAKE
#!/usr/bin/env bash
n=\$(cat "$WORK/$1.count" 2>/dev/null || echo 0); echo \$((n + 1)) >"$WORK/$1.count"
[ ! -e "$WORK/dir" ] || { echo "target exists" >&2; exit 3; }
mkdir "$WORK/dir"
if [ "\$n" -lt $2 ]; then echo "$3" >&2; exit 1; fi
echo done
FAKE
  chmod +x "$WORK/$1"
}
run() { rm -rf "$WORK/dir"; code=0; RETRY_WAITS=0,0,0 "$SCRIPT" --clean "$WORK/dir" -- "$WORK/$1" >"$WORK/out" 2>&1 || code=$?; }

STREAM='scaffold: go mod tidy: verifying module: x@v1: reading https://sum.golang.org/tile/8/0/x086/067: stream error: stream ID 281; INTERNAL_ERROR; received from peer'
fake flaky 2 "$STREAM"; run flaky
check "a sum.golang.org stream reset is retried on a clean directory, and the third attempt passes" \
  '[ "$code" -eq 0 ] && [ "$(cat "$WORK/flaky.count")" -eq 3 ] && grep -q "attempt 2 of 4" "$WORK/out"'

# A docker build of the codegen image (its go install verifies modules), without --clean: BuildKit prefixes the step
# and its time, as on main's ci of 2026-12-11.
BUILDKIT='#12 77.14 pkg/mod/github.com/bufbuild/buf@v1.75.0/private/x.go:18:2: buf.build/gen/go/x@v2.0.1: verifying module: buf.build/gen/go/x@v2.0.1: reading https://sum.golang.org/tile/8/0/x270/148: stream error: stream ID 259; INTERNAL_ERROR; received from peer'
cat >"$WORK/build" <<FAKE
#!/usr/bin/env bash
n=\$(cat "$WORK/build.count" 2>/dev/null || echo 0); echo \$((n + 1)) >"$WORK/build.count"
if [ "\$n" -lt 1 ]; then echo '$BUILDKIT' >&2; exit 1; fi
echo built
FAKE
chmod +x "$WORK/build"
code=0; RETRY_WAITS=0,0,0 "$SCRIPT" -- "$WORK/build" >"$WORK/out" 2>&1 || code=$?
check "a docker build's sum.golang.org stream reset is retried without --clean, and the second attempt passes" \
  '[ "$code" -eq 0 ] && [ "$(cat "$WORK/build.count")" -eq 2 ] && grep -q built "$WORK/out"'

fake down 9 "go: github.com/a/b@v1: Get \"https://proxy.golang.org/github.com/a/b/@v/v1.mod\": dial tcp: i/o timeout"; run down
check "a proxy.golang.org fault four times fails with the last error" \
  '[ "$code" -eq 1 ] && [ "$(cat "$WORK/down.count")" -eq 4 ] && grep -q "failed 4 times" "$WORK/out"'

fake mismatch 9 "verifying github.com/a/b@v1: checksum mismatch (sum.golang.org); SECURITY ERROR"; run mismatch
check "a checksum mismatch is never retried" '[ "$code" -eq 1 ] && [ "$(cat "$WORK/mismatch.count")" -eq 1 ]'

fake broken 9 "scaffold: template api/main.go: undefined function"; run broken
check "a failure that is not a Go network fault is not retried" '[ "$code" -eq 1 ] && [ "$(cat "$WORK/broken.count")" -eq 1 ]'

fake elsewhere 9 "Get \"https://example.com/x\": stream error: stream ID 1; INTERNAL_ERROR"; run elsewhere
check "a network fault on a host other than the Go proxy or checksum database is not retried" \
  '[ "$code" -eq 1 ] && [ "$(cat "$WORK/elsewhere.count")" -eq 1 ]'

fake fine 0 ""; run fine
check "a command that passes runs once and keeps its output" '[ "$code" -eq 0 ] && [ "$(cat "$WORK/fine.count")" -eq 1 ] && grep -q done "$WORK/out"'

code=0; "$SCRIPT" "$WORK/fine" >/dev/null 2>&1 || code=$?
check "no -- is a usage error" '[ "$code" -eq 2 ]'
code=0; RETRY_WAITS=x "$SCRIPT" -- true >/dev/null 2>&1 || code=$?
check "a bad RETRY_WAITS is a usage error" '[ "$code" -eq 2 ]'

[ "$fails" -eq 0 ] || { echo "$fails check(s) failed" >&2; exit 1; }
