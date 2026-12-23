#!/usr/bin/env bash
# Exercises release.sh's decisions against fake gh, docker and npm: nothing reaches a registry, npm or GitHub.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/pkg" "$work/codegen"
echo '{"name": "@example/pkg"}' >"$work/pkg/package.json"
echo 'FROM example/base@sha256:0' >"$work/codegen/Dockerfile"
export CALLS="$work/calls" GITHUB_SHA=1111111111111111111111111111111111111111 GITHUB_REPOSITORY=example/kit
other=2222222222222222222222222222222222222222
export RETRY_WAITS=0,0,0

cat >"$work/bin/gh" <<'EOF'
#!/usr/bin/env bash
echo "gh $*" >>"$CALLS"
if [ -n "${FAKE_GH_FAIL:-}" ]; then echo "HTTP 500" >&2; exit 1; fi
case "$*" in
  *matching-refs*) printf '%s\n' "${FAKE_TAG_AT:-}" ;;
  */compare/*) printf '%s\n' "${FAKE_COMPARE:-}" ;;
  */releases/tags/*)
    case "${FAKE_RELEASE:-absent}" in
      absent) echo '{"message":"Not Found","status":"404"}'; echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
      error) echo '{"message":"Server Error","status":"502"}'; echo "gh: Server Error (HTTP 502)" >&2; exit 1 ;;
      *) echo "$FAKE_RELEASE" ;;
    esac ;;
  */releases\ *) echo https://example/releases/new ;;
  *workflows/cross-product.yml*) printf '%s\n' "${FAKE_CROSS_GREEN:-1}" ;;
  *actions/workflows*) printf '%s\n' "${FAKE_GREEN:-1}" ;;
esac
EOF
cat >"$work/bin/docker" <<'EOF'
#!/usr/bin/env bash
echo "docker $*" >>"$CALLS"
case "$1" in
  build)
    if [ -n "${FAKE_BUILD_RESETS:-}" ] && [ "$(grep -c '^docker build' "$CALLS")" -le "$FAKE_BUILD_RESETS" ]; then
      echo 'go: example.com/m: Get "https://proxy.golang.org/x": stream error: INTERNAL_ERROR' >&2; exit 1
    fi ;;
  run) [ -z "${FAKE_LINT_FAILS:-}" ] || { echo "proto/a.proto:1:1: an error" >&2; exit 1; } ;;
  pull)
    case "$FAKE_IMAGE" in
      absent) echo "Error response from daemon: manifest unknown" >&2; exit 1 ;;
      error) echo "Error response from daemon: denied" >&2; exit 1 ;;
    esac ;;
  push)
    if [ "$(grep -c '^docker push' "$CALLS")" -le "${FAKE_PUSH_FAILS:-0}" ]; then echo "${FAKE_PUSH_ERROR:-unknown blob}"; exit 1; fi ;;
  inspect) if [[ "$*" == *RepoDigests* ]]; then echo "image@sha256:0"; else echo "$FAKE_IMAGE"; fi ;;
esac
EOF
real_git="$(command -v git)"
export real_git RELEASE_PUSH_PAUSE=0
cat >"$work/bin/git" <<'EOF'
#!/usr/bin/env bash
if [ "$*" = "rev-parse HEAD" ]; then echo "${FAKE_CHECKOUT:-$GITHUB_SHA}"; else exec "$real_git" "$@"; fi
EOF
cat >"$work/bin/npm" <<'EOF'
#!/usr/bin/env bash
echo "npm $*" >>"$CALLS"
if [ "$1" = view ]; then
  case "$FAKE_NPM" in
    no-package) echo "npm error code E404" >&2; exit 1 ;;
    no-version) ;;
    error) echo "npm error code ETIMEDOUT" >&2; exit 1 ;;
    *) printf '{"version": "1.2.3", "gitHead": "%s"}\n' "$FAKE_NPM" ;;
  esac
fi
EOF
chmod +x "$work/bin/"*
export PATH="$work/bin:$PATH"

failures=0
# expect <case> <exit status> <write the run must make, or -> <release.sh arguments...>
expect() {
  local name="$1" want="$2" write="$3" got=0
  shift 3
  : >"$CALLS"
  (cd "$work" && "$here/release.sh" "$@") >"$work/out" 2>&1 || got=$?
  local wrote
  wrote="$(grep -E '^(gh api repos/[^ ]+/git/refs |gh api repos/[^ ]+/releases -f|docker push|npm publish)' "$CALLS" || true)"
  if [ "$got" != "$want" ]; then
    echo "FAIL: $name: exit $got, want $want"; cat "$work/out"; failures=$((failures + 1))
  elif [ "$write" = - ] && [ -n "$wrote" ]; then
    echo "FAIL: $name: wrote $wrote"; failures=$((failures + 1))
  elif [ "$write" != - ] && ! grep -qF -- "$write" <<<"$wrote"; then
    echo "FAIL: $name: did not write $write (wrote: ${wrote:-nothing})"; failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

export GITHUB_REF=refs/heads/main FAKE_TAG_AT="" FAKE_GREEN=1
expect "verify: a new version on main with green CI" 0 - verify v1.2.3
expect "verify: a version that is not vX.Y.Z" 1 - verify 1.2.3
GITHUB_REF=refs/heads/other expect "verify: not on main" 1 - verify v1.2.3
FAKE_GREEN=0 expect "verify: no green CI for the commit" 1 - verify v1.2.3
FAKE_CROSS_GREEN=0 expect "verify: green CI but no green cross product for the commit" 1 - verify v1.2.3
if grep -q "dispatch cross-product.yml on main" "$work/out"; then
  echo "PASS: verify: a missing cross product says how to get one"
else
  echo "FAIL: verify: a missing cross product does not say to dispatch it"; cat "$work/out"; failures=$((failures + 1))
fi
# Only main's own runs count: ci.yml's on the push, cross-product.yml's dispatched one.
expect "verify: asks for the runs of this commit on main" 0 - verify v1.2.3
for want in "workflows/ci.yml/runs?head_sha=${GITHUB_SHA}&branch=main&event=push&status=success" \
  "workflows/cross-product.yml/runs?head_sha=${GITHUB_SHA}&branch=main&event=workflow_dispatch&status=success"; do
  if grep -qF -- "$want" "$CALLS"; then
    echo "PASS: verify: asks for $want"
  else
    echo "FAIL: verify: did not ask for $want"; cat "$CALLS"; failures=$((failures + 1))
  fi
done
FAKE_TAG_AT=$GITHUB_SHA expect "verify: tags of this commit (a resumed run)" 0 - verify v1.2.3
FAKE_TAG_AT=$other expect "verify: a tag of another commit" 1 - verify v1.2.3

# A commit of main behind its head: RELEASE_SHA, checked against GITHUB_SHA, and every question is then asked of it.
export RELEASE_SHA=$other
FAKE_COMPARE=ahead expect "verify: a commit main's head is ahead of" 0 - verify v1.2.3
for want in "repos/example/kit/compare/${other}...${GITHUB_SHA} --jq .status" \
  "workflows/ci.yml/runs?head_sha=${other}&branch=main&event=push&status=success" \
  "workflows/cross-product.yml/runs?head_sha=${other}&branch=main&event=workflow_dispatch&status=success"; do
  if grep -qF -- "$want" "$CALLS"; then
    echo "PASS: verify: a named commit: asks for $want"
  else
    echo "FAIL: verify: a named commit: did not ask for $want"; cat "$CALLS"; failures=$((failures + 1))
  fi
done
FAKE_COMPARE=diverged expect "verify: a commit of another branch" 1 - verify v1.2.3
FAKE_COMPARE=behind expect "verify: a commit ahead of main" 1 - verify v1.2.3
FAKE_COMPARE="" expect "verify: GitHub does not say where the commit stands" 1 - verify v1.2.3
FAKE_COMPARE=ahead FAKE_GREEN=0 expect "verify: a commit of main without green CI" 1 - verify v1.2.3
FAKE_COMPARE=ahead FAKE_CROSS_GREEN=0 expect "verify: a commit of main without a green cross product" 1 - verify v1.2.3
FAKE_COMPARE=ahead FAKE_TAG_AT=$GITHUB_SHA expect "verify: the version is tagged at main's head, not at the commit" 1 - verify v1.2.3
RELEASE_SHA=main expect "verify: a commit that is not a full SHA" 1 - verify v1.2.3
expect "tag: a named commit is the one tagged" 0 "gh api repos/example/kit/git/refs -f ref=refs/tags/v1.2.3 -f sha=$other" tag v1.2.3
FAKE_IMAGE=absent FAKE_CHECKOUT=$other expect "image: a named commit is built from its own checkout" 0 "docker push example/codegen:v1.2.3" image example/codegen:v1.2.3
if grep -qF -- "--label org.opencontainers.image.revision=$other" "$CALLS"; then
  echo "PASS: image: a named commit's image carries its revision"
else
  echo "FAIL: image: a named commit's image is not labelled with it"; failures=$((failures + 1))
fi
FAKE_IMAGE=absent expect "image: a checkout of another commit is not built" 1 - image example/codegen:v1.2.3
unset RELEASE_SHA

expect "tag: absent is created" 0 "gh api repos/example/kit/git/refs -f ref=refs/tags/v1.2.3 -f sha=$GITHUB_SHA" tag v1.2.3
FAKE_TAG_AT=$GITHUB_SHA expect "tag: already this commit's is skipped" 0 - tag v1.2.3
FAKE_TAG_AT=$other expect "tag: another commit's is refused" 1 - tag v1.2.3
FAKE_GH_FAIL=1 expect "tag: GitHub cannot answer" 1 - tag v1.2.3

FAKE_IMAGE=absent expect "image: absent is built and pushed" 0 "docker push example/codegen:v1.2.3" image example/codegen:v1.2.3
order="$(grep -oE '^docker (build|run|push)' "$CALLS" | tr '\n' ' ')"
if [ "$order" = "docker build docker run docker push " ]; then
  echo "PASS: image: built, then lint, then pushed"
else
  echo "FAIL: image: ran $order"; failures=$((failures + 1))
fi
# The one pull is image_state's, of the tag itself: a base image pulled into the daemon first breaks the push.
if [ "$(grep -cE '^docker (pull|image inspect)' "$CALLS")" = "$(grep -c '^docker pull --quiet example/codegen:v1.2.3$' "$CALLS")" ]; then
  echo "PASS: image: no base image is pulled before the build"
else
  echo "FAIL: image: pulled $(grep -E '^docker (pull|image inspect)' "$CALLS" | tr '\n' ';')"; failures=$((failures + 1))
fi
FAKE_IMAGE=absent FAKE_BUILD_RESETS=2 expect "image: a build that fails twice on the Go proxy is retried" 0 "docker push example/codegen:v1.2.3" image example/codegen:v1.2.3
FAKE_IMAGE=absent FAKE_PUSH_FAILS=2 expect "image: a push that ends in unknown blob twice is repeated" 0 "docker push example/codegen:v1.2.3" image example/codegen:v1.2.3
if [ "$(grep -c '^docker push' "$CALLS")" = 3 ]; then echo "PASS: image: pushed three times"; else echo "FAIL: image: pushed $(grep -c '^docker push' "$CALLS") times"; failures=$((failures + 1)); fi
FAKE_IMAGE=absent FAKE_PUSH_FAILS=9 expect "image: a push that never gets through fails after five" 1 "docker push example/codegen:v1.2.3" image example/codegen:v1.2.3
if [ "$(grep -c '^docker push' "$CALLS")" = 5 ]; then echo "PASS: image: pushed five times"; else echo "FAIL: image: pushed $(grep -c '^docker push' "$CALLS") times"; failures=$((failures + 1)); fi
FAKE_IMAGE=absent FAKE_PUSH_FAILS=9 FAKE_PUSH_ERROR=denied expect "image: any other push failure is not repeated" 1 "docker push example/codegen:v1.2.3" image example/codegen:v1.2.3
if [ "$(grep -c '^docker push' "$CALLS")" = 1 ]; then echo "PASS: image: pushed once"; else echo "FAIL: image: pushed $(grep -c '^docker push' "$CALLS") times"; failures=$((failures + 1)); fi
FAKE_IMAGE=absent FAKE_LINT_FAILS=1 expect "image: one that fails lint is not pushed" 1 - image example/codegen:v1.2.3
FAKE_IMAGE=$GITHUB_SHA expect "image: already this commit's is skipped" 0 - image example/codegen:v1.2.3
FAKE_IMAGE=$GITHUB_SHA FAKE_LINT_FAILS=1 expect "image: already this commit's, yet it fails lint" 1 - image example/codegen:v1.2.3
FAKE_IMAGE=$other expect "image: another revision is never overwritten" 1 - image example/codegen:v1.2.3
FAKE_IMAGE="" expect "image: a tag without a revision label is refused" 1 - image example/codegen:v1.2.3
FAKE_IMAGE=error expect "image: the registry cannot answer" 1 - image example/codegen:v1.2.3

FAKE_NPM=no-package expect "npm: a package never published is published" 0 "npm publish --tag latest" npm pkg v1.2.3
FAKE_NPM=no-version expect "npm: a new version is published" 0 "npm publish --tag latest" npm pkg v1.2.3
FAKE_NPM=no-version expect "npm: a pre-release goes under next" 0 "npm publish --tag next" npm pkg v1.2.3-rc.1
FAKE_NPM=$GITHUB_SHA expect "npm: already published from this commit is skipped" 0 - npm pkg v1.2.3
FAKE_NPM=$other expect "npm: published from another commit is refused" 1 - npm pkg v1.2.3
FAKE_NPM=error expect "npm: the registry cannot answer" 1 - npm pkg v1.2.3

FAKE_TAG_AT=$GITHUB_SHA expect "release: absent is created with generated notes" 0 \
  "gh api repos/example/kit/releases -f tag_name=v1.2.3 -F generate_release_notes=true -F prerelease=false" release v1.2.3
FAKE_TAG_AT=$GITHUB_SHA expect "release: a pre-release is marked one" 0 \
  "gh api repos/example/kit/releases -f tag_name=v1.2.3-rc.1 -F generate_release_notes=true -F prerelease=true" release v1.2.3-rc.1
FAKE_TAG_AT=$GITHUB_SHA FAKE_RELEASE=https://example/releases/1 expect "release: one that exists is skipped (a resumed run)" 0 - release v1.2.3
FAKE_TAG_AT=$GITHUB_SHA FAKE_RELEASE=error expect "release: GitHub cannot say whether it exists" 1 - release v1.2.3
expect "release: no tag yet" 1 - release v1.2.3
FAKE_TAG_AT=$other expect "release: the tag is another commit's" 1 - release v1.2.3

if [ "$failures" -gt 0 ]; then
  echo "$failures release.sh case(s) failed"
  exit 1
fi
