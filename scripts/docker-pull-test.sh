#!/usr/bin/env bash
# shellcheck disable=SC2016 # the checks are eval'd strings, expanded when they run
# Exercises docker-pull.sh against a fake docker and a fake sleep: a pull that fails on a registry 5xx or a rate limit is
# retried, one that fails four times fails with its last error, an unknown manifest or a denied pull is never retried,
# an image already in the store is not pulled, and a Dockerfile's FROM lines give its base images, less scratch and its
# own stages.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/docker-pull.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"
export CALLS="$WORK/calls" COUNTS="$WORK/counts"

# The fake docker: `image inspect <ref>` passes only for the refs in FAKE_PRESENT; `pull -q [--platform <p>] <ref>`
# fails FAKE_FAILS times per ref with FAKE_ERROR, then passes.
cat >"$WORK/bin/docker" <<'FAKE'
#!/usr/bin/env bash
echo "docker $*" >>"$CALLS"
case "$1 $2" in
  "image inspect") [[ " ${FAKE_PRESENT:-} " == *" $3 "* ]] ;;
  "pull -q")
    ref="${*: -1}"
    key="$(tr -c 'a-z0-9' _ <<<"$ref")"
    n=$(($(cat "$COUNTS/$key" 2>/dev/null || echo 0) + 1))
    echo "$n" >"$COUNTS/$key"
    if [ "$n" -le "${FAKE_FAILS:-0}" ]; then echo "$FAKE_ERROR" >&2; exit 1; fi
    echo "$ref" ;;
  *) echo "fake docker: unexpected: $*" >&2; exit 3 ;;
esac
FAKE
cat >"$WORK/bin/sleep" <<'FAKE'
#!/usr/bin/env bash
echo "sleep $*" >>"$CALLS"
FAKE
chmod +x "$WORK/bin/docker" "$WORK/bin/sleep"

GOLANG="golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28"
NODE="node:24.22.3-trixie-slim@sha256:4d00acb4bcc42c454c4eb801526f7ad7f772ea3bd4fd168c5cc2e384abcbb9d4"
HUB500="Error response from daemon: Get \"https://registry-1.docker.io/v2/library/golang/manifests/sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28\": received unexpected HTTP status: 500 Internal Server Error"
HUB_TOKEN_TIMEOUT="Error response from daemon: Get \"https://registry-1.docker.io/v2/library/golang/manifests/sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28\": Get \"https://auth.docker.io/token?account=githubactions&scope=repository%3Alibrary%2Fgolang%3Apull&service=registry.docker.io\": net/http: request canceled (Client.Timeout exceeded while awaiting headers)"
cat >"$WORK/Dockerfile" <<EOF
# syntax=docker/dockerfile:1
FROM --platform=linux/amd64 $GOLANG AS build
RUN true
from $NODE as runtime
FROM build AS test
FROM scratch
COPY --from=runtime / /
EOF

# run <want-exit> [env...] -- <args...>: the script's exit must be want-exit; its output is in $WORK/out.
run() {
  local want="$1" code=0 envs=()
  shift
  while [ "$1" != -- ]; do envs+=("$1"); shift; done
  shift
  : >"$CALLS"
  rm -rf "$COUNTS"
  mkdir "$COUNTS"
  env PATH="$WORK/bin:$PATH" "${envs[@]}" "$BASH" "$SCRIPT" "$@" >"$WORK/out" 2>&1 || code=$?
  [ "$code" -eq "$want" ] || { echo "FAIL exit $code, want $want:" >&2; cat "$WORK/out" "$CALLS" >&2; exit 1; }
}
calls() { grep -c -- "^$1" "$CALLS" || true; }
check() {
  local name="$1"
  shift
  "$@" || { echo "FAIL $name" >&2; cat "$WORK/out" "$CALLS" >&2; exit 1; }
  echo "PASS $name"
}

run 0 -- "$GOLANG"
check "a pull that passes at once is made once and never waits" \
  test "$(calls "docker pull")" -eq 1 -a "$(calls sleep)" -eq 0

run 0 FAKE_FAILS=2 "FAKE_ERROR=$HUB500" -- "$GOLANG"
check "a registry 500 is retried, waiting 5 then 15 s" \
  test "$(calls "docker pull")" -eq 3 -a "$(sed -n 's/^sleep //p' "$CALLS" | paste -sd,)" = 5,15

run 0 FAKE_FAILS=1 "FAKE_ERROR=toomanyrequests: You have reached your pull rate limit." -- "$GOLANG"
check "a rate limit is retried" test "$(calls "docker pull")" -eq 2

run 0 FAKE_FAILS=1 "FAKE_ERROR=Error response from daemon: Get \"https://mcr.microsoft.com/v2/\": net/http: TLS handshake timeout" -- "$GOLANG"
check "a TLS handshake timeout is retried" test "$(calls "docker pull")" -eq 2

run 0 FAKE_FAILS=1 "FAKE_ERROR=$HUB_TOKEN_TIMEOUT" -- "$GOLANG"
check "a registry token request that times out is retried" test "$(calls "docker pull")" -eq 2

run 1 FAKE_FAILS=9 "FAKE_ERROR=$HUB500" RETRY_WAITS=1,2,3 -- "$GOLANG"
check "four registry 500s fail with the last error, waiting RETRY_WAITS" \
  eval 'test "$(calls "docker pull")" -eq 4 -a "$(sed -n "s/^sleep //p" "$CALLS" | paste -sd,)" = 1,2,3 &&
    grep -q "failed 4 times on a transient registry fault" "$WORK/out" && grep -q "500 Internal Server Error" "$WORK/out"'

run 1 FAKE_FAILS=1 "FAKE_ERROR=Error response from daemon: manifest for $GOLANG not found: manifest unknown: manifest unknown" -- "$GOLANG"
check "an unknown manifest is never retried" test "$(calls "docker pull")" -eq 1 -a "$(calls sleep)" -eq 0

run 1 FAKE_FAILS=1 "FAKE_ERROR=Error response from daemon: pull access denied for x, repository does not exist or may require 'docker login': denied: requested access to the resource is denied" -- x
check "a denied pull is never retried" test "$(calls "docker pull")" -eq 1 -a "$(calls sleep)" -eq 0

run 1 FAKE_FAILS=1 "FAKE_ERROR=Error response from daemon: Get \"https://registry-1.docker.io/v2/\": unauthorized: incorrect username or password (HTTP status: 503)" -- "$GOLANG"
check "an unauthorized answer is never retried, whatever status it carries" test "$(calls "docker pull")" -eq 1

run 0 "FAKE_PRESENT=$GOLANG" -- "$GOLANG" "$NODE"
check "an image already in the store is not pulled" \
  eval 'test "$(calls "docker pull")" -eq 1 && grep -qxF "docker pull -q $NODE" "$CALLS"'

run 0 -- -f "$WORK/Dockerfile"
check "a Dockerfile gives its FROM images, less scratch and its own stages" \
  eval 'test "$(calls "docker pull")" -eq 2 && grep -qxF "docker pull -q $GOLANG" "$CALLS" &&
    grep -qxF "docker pull -q $NODE" "$CALLS"'

run 0 -- --platform linux/amd64 -f "$WORK/Dockerfile" "$GOLANG"
check "an image named twice is pulled once, on the platform asked for" \
  eval 'test "$(calls "docker pull")" -eq 2 && grep -qxF "docker pull -q --platform linux/amd64 $GOLANG" "$CALLS"'

run 2 -- -f "$WORK/missing"
check "a missing Dockerfile is a usage error" grep -q "no Dockerfile at" "$WORK/out"

run 2 --
check "no image is a usage error" grep -q usage "$WORK/out"
