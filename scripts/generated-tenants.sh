#!/usr/bin/env bash
# Kit CI only: generates a tenant from each configuration, in order, and runs the tenant's own CI steps and smoke test
# on it: generated-tenants.sh <work-dir> (<tenantkit.yaml>... | --indices <first> <last>), the indices being those of
# `tenantkit cross-product`. One failing configuration does not stop the rest; the exit is 0 only when none failed.
# Steps that cannot tell two tenants with the same files apart run once for them (see code_key).
# A tenant's UI tests run under the generated role set; under the four edited ones as well only where they can show
# something new, once per distinct ui/ tree and role set: for --indices, at the indices `tenantkit cross-product
# role-sets` lists; for configuration files, at every one unless GENERATED_TENANTS_ROLE_SETS=generated (ci.yml sets it
# for the configurations role-set-configs.sh does not list).
# Needs Go, Docker, shellcheck, and for a tenant with a UI Node and pnpm; under CI, a PostgreSQL server
# (TENANTKIT_TEST_POSTGRES).
set -euo pipefail

KIT="$(cd "$(dirname "$0")/.." && pwd)"
SELF="$KIT/scripts/$(basename "$0")"
USAGE="usage: generated-tenants.sh <work-dir> (<tenantkit.yaml>... | --indices <first> <last>)"
REVISION="${GITHUB_SHA:-$(git -C "$KIT" rev-parse HEAD)}"

# --- The steps, each run inside the tenant's directory. A test replaces them (GENERATED_TENANTS_HOOKS). ---

# generate <config> <dir>: the tenant, from this checkout's kit.
# Its last step is the tenant's `go mod tidy`, which looks every module up on sum.golang.org: a network fault there is
# retried on a fresh directory, anything else is not (retry-on-go-network.sh).
generate() {
  "$KIT/scripts/retry-on-go-network.sh" --clean "$2" -- "$STATE/bin/tenantkit" new --config "$1" --kit-path "$KIT/go" "$2"
}

# overlay <config> <dir>: a covering configuration's own tenant-owned files (testdata/overlays/<name>/, see its
# README; a test names another directory in GENERATED_TENANTS_OVERLAYS), laid over its tenant so the tenant's own steps
# exercise what the kit lets a tenant replace. A path the tenant's tenantkit.sum lists as kit-owned, tenantkit.yaml or
# tenantkit.sum is refused.
overlay() {
  local from rel owned
  from="${GENERATED_TENANTS_OVERLAYS:-$KIT/testdata/overlays}/$(basename "$1" .yaml)"
  [ -d "$from" ] || return 0
  owned="$({ sed -n 's/^[0-9a-f]\{64\}  //p' "$2/tenantkit.sum"; printf '%s\n' tenantkit.sum tenantkit.yaml; } | sort -u)"
  while IFS= read -r -d '' rel; do
    rel="${rel#./}"
    if grep -qxF -- "$rel" <<<"$owned"; then
      echo "overlay: $from holds $rel, which the kit owns" >&2
      return 1
    fi
  done < <(cd "$from" && find . -type f -print0)
  step "overlay: $(basename "$from")"
  cp -R "$from/." "$2/"
}

# codegen_image <config>: the codegen image at the tag the tenant runs, which `tenantkit new` already generates with:
# loaded by the workflow, or built here once.
codegen_image() {
  CODEGEN_IMAGE="ghcr.io/davcs86/homelab-tenant-kit/codegen:$(sed -n 's/^kit: *//p' "$1")"
  docker image inspect "$CODEGEN_IMAGE" >/dev/null 2>&1 || {
    # Its base images are pulled first, a registry fault retried (docker-pull.sh); its go install fetches and verifies
    # modules, a proxy or sum transport fault retried (retry-on-go-network.sh).
    step "build the codegen image (once)" "$KIT/scripts/docker-pull.sh" -f "$KIT/codegen/Dockerfile" &&
      "$KIT/scripts/retry-on-go-network.sh" -- docker build -f "$KIT/codegen/Dockerfile" -t "$CODEGEN_IMAGE" "$KIT"
  }
}

# The base images of the tenant's Dockerfiles, and the pinned images its scripts run (its directory, its database), in
# the image store: pruning the build cache then costs no pull, and a registry 5xx, rate limit or timeout is retried
# (docker-pull.sh) instead of failing the smoke test's `docker run`.
pinned_images() {
  local file args=()
  for file in api/Dockerfile ui/Dockerfile; do [ ! -f "$file" ] || args+=(-f "$file"); done
  mapfile -t -O "${#args[@]}" args < <(grep -ohE "$PINNED_IMAGE" scripts/*.sh 2>/dev/null | sort -u)
  [ "${#args[@]}" -eq 0 ] || "$KIT/scripts/docker-pull.sh" "${args[@]}"
}
PINNED_IMAGE='[a-z0-9][a-z0-9./_-]*:[A-Za-z0-9._-]+@sha256:[0-9a-f]{64}'

# Every configuration, before its first Go step: the tenant's modules, downloaded with retries on a proxy or checksum
# database stream reset and verified against its go.sum (go-mod-download.sh).
mod_download() {
  step "go mod download, retried, then go mod verify" "$KIT/scripts/go-mod-download.sh" .
}

# Every configuration: the steps that read tenantkit.yaml or the manifest, and the cheap ones.
steps_always() {
  local unformatted
  step "buf lint" docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/workspace" "$CODEGEN_IMAGE" lint
  step "generated code is fresh"
  git init -q
  git add --all
  go tool tenantkit gen
  git add --intent-to-add --all
  git diff --exit-code
  step "gofmt"
  unformatted="$(gofmt -l .)"
  if [ -n "$unformatted" ]; then echo "$unformatted"; return 1; fi
  step "tenantkit check" go tool tenantkit check
  step "manifest contract test" scripts/platform-manifest-test.sh
  step "shellcheck" shellcheck scripts/*.sh
}

# Once per code key: the tenant's Go checks, its image and the image's smoke test.
steps_code() {
  local rev
  step "go vet" go vet ./...
  step "staticcheck" go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
  step "go test" go test -race ./...
  pinned_images
  step "build the image"
  # The replace directive points outside the build context, so the kit goes in through vendor/.
  go mod vendor
  docker build -f api/Dockerfile --label "org.opencontainers.image.revision=${REVISION}" -t tenant-api:ci .
  rev="$(docker inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' tenant-api:ci)"
  test "$rev" = "$REVISION"
  step "smoke test" scripts/smoke.sh tenant-api:ci
}

# Once per batch, at the first tenant with a UI: this checkout's UI packages, packed.
ui_setup() {
  local pkg
  [ ! -d "$STATE/kit-ui-packs" ] || return 0
  step "UI: pack this checkout's kit packages (once)"
  (cd "$KIT/ui" && pnpm install --frozen-lockfile && pnpm build)
  mkdir "$STATE/kit-ui-packs.new"
  for pkg in tenant-kit-server tenant-kit-ui; do
    (cd "$KIT/ui/packages/$pkg" && pnpm pack --pack-destination "$STATE/kit-ui-packs.new")
  done
  mv "$STATE/kit-ui-packs.new" "$STATE/kit-ui-packs"
}

# steps_ui <checked> <all|generated>: the UI's end-to-end and visual tests, under every role set or the generated one
# only; "checked" when this ui/ tree already passed pnpm check and its image in this batch.
steps_ui() {
  local dir="$PWD" sets=(--all-role-sets) which="every role set"
  if [ "$2" = generated ]; then
    sets=()
    which="the generated role set (the others run where this ui/ tree and role set come first)"
  fi
  ui_setup
  # The script refuses a git work tree; this copy's repository only served the freshness check.
  rm -rf .git
  step "UI: build and exercise $which against this checkout's kit packages"
  KIT_UI_PACKS="$STATE/kit-ui-packs" KIT_UI_BROWSERS="$STATE/kit-ui-browsers" KIT_UI_SKIP_CHECK="${1:+1}" \
    "$KIT/scripts/generated-ui-smoke.sh" "$dir" "${sets[@]}"
}

# Once per ui/ tree: the UI image builds and runs as uid 10001 on a read-only root.
steps_ui_only() {
  step "UI: the image builds and runs hardened"
  docker build -t tenant-ui:ci ui
  scripts/ui-smoke.sh tenant-ui:ci
}

# --- The runner. ---

# step <name> [command...]: names what runs next in the log, then runs the command if one is given.
step() {
  echo "--- $1 ($(date -u +%H:%M:%S))"
  shift
  [ "$#" -eq 0 ] || "$@"
}

# tree_key <dir> [extra-file]: a hash of every file and link under dir, by path and content.
tree_key() {
  (
    cd "$1"
    find . -path ./.git -prune -o -type f ! -path ./tenantkit.yaml -print0 | sort -z | xargs -0 -r sha256sum
    find . -path ./.git -prune -o -type l -printf '%p -> %l\n' | sort
  ) | sha256sum | cut -d' ' -f1
}

# code_key: what the once-per-key steps can see of a tenant: every file but tenantkit.yaml, and of tenantkit.yaml
# the two lines generated-ui-smoke.sh reads. Two tenants with one key are the same code.
code_key() {
  { tree_key .; grep -E '^(identity|external_accounts):' tenantkit.yaml || true; } | sha256sum | cut -d' ' -f1
}

# one <label> <config> <dir> <all|generated>: one configuration's steps, its UI under those role sets; its result goes
# to $STATE/result (absent: it failed).
one() {
  local label="$1" config="$2" dir="$3" role_sets="$4" key ui_key="" same checked=""
  rm -f "$STATE/result"
  codegen_image "$config"
  step "generate"
  generate "$config" "$dir"
  overlay "$config" "$dir"
  cd "$dir"
  mod_download
  steps_always
  key="$(code_key)"
  if [ -f "$STATE/passed/$key" ]; then
    same="$(cat "$STATE/passed/$key")"
    echo "--- the same code as $same passed its remaining steps: not run again"
    echo "same code as $same" >"$STATE/result"
    return 0
  fi
  if [ -d ui ]; then ui_key="$(tree_key ui)"; fi
  steps_code
  if [ -n "$ui_key" ]; then
    [ ! -f "$STATE/ui-passed/$ui_key" ] || checked=1
    steps_ui "$checked" "$role_sets"
    if [ -z "$checked" ]; then
      steps_ui_only
      echo "$label" >"$STATE/ui-passed/$ui_key"
    else
      echo "--- the same ui/ as $(cat "$STATE/ui-passed/$ui_key") passed pnpm check and its image: not run again"
    fi
  fi
  echo "$label" >"$STATE/passed/$key"
  echo passed >"$STATE/result"
}

if [ "${1:-}" = --one ]; then
  STATE="$2"
  # shellcheck disable=SC1090 # a test's replacements for the steps
  [ -z "${GENERATED_TENANTS_HOOKS:-}" ] || . "$GENERATED_TENANTS_HOOKS"
  one "$3" "$4" "$5" "$6"
  exit 0
fi

WORK="${1:?$USAGE}"
shift
mkdir -p "$WORK"
WORK="$(cd "$WORK" && pwd)"
STATE="$WORK/state"
rm -rf "$STATE" "$WORK/tenant"
mkdir -p "$STATE/bin" "$STATE/passed" "$STATE/ui-passed" "$STATE/logs" "$STATE/configs"
# shellcheck disable=SC1090 # a test's replacements for the steps
[ -z "${GENERATED_TENANTS_HOOKS:-}" ] || . "$GENERATED_TENANTS_HOOKS"

# batch_setup: once, before the first configuration.
if ! declare -F batch_setup >/dev/null; then
  batch_setup() { go -C "$KIT/go" build -o "$STATE/bin/tenantkit" ./cmd/tenantkit; }
fi
batch_setup

labels=()
configs=()
role_sets=()
if [ "${1:-}" = --indices ]; then
  # shellcheck disable=SC2015 # the last command runs when a test before it is false, as meant
  [ "$#" -eq 3 ] && [[ "$2" =~ ^[0-9]+$ ]] && [[ "$3" =~ ^[0-9]+$ ]] && [ "$2" -le "$3" ] || { echo "$USAGE" >&2; exit 2; }
  "$STATE/bin/tenantkit" cross-product role-sets >"$STATE/role-sets"
  for i in $(seq "$2" "$3"); do
    "$STATE/bin/tenantkit" cross-product get "$i" >"$STATE/configs/$i.yaml"
    labels+=("#$i")
    configs+=("$STATE/configs/$i.yaml")
    if grep -qx -- "$i" "$STATE/role-sets"; then role_sets+=(all); else role_sets+=(generated); fi
  done
else
  [ "$#" -gt 0 ] || { echo "$USAGE" >&2; exit 2; }
  case "${GENERATED_TENANTS_ROLE_SETS:=all}" in
    all | generated) ;;
    *) echo "generated-tenants.sh: GENERATED_TENANTS_ROLE_SETS is all or generated, not $GENERATED_TENANTS_ROLE_SETS" >&2; exit 2 ;;
  esac
  for config in "$@"; do
    [ -f "$config" ] || { echo "generated-tenants.sh: no configuration $config" >&2; exit 2; }
    labels+=("$(basename "$config" .yaml)")
    configs+=("$(cd "$(dirname "$config")" && pwd)/$(basename "$config")")
    role_sets+=("$GENERATED_TENANTS_ROLE_SETS")
  done
fi

containers() { docker ps -q --no-trunc | sort; }

failed=0
for n in "${!labels[@]}"; do
  label="${labels[$n]}"
  config="${configs[$n]}"
  choices="$(grep -E '^(parts|store|identity|acl|service_auth|exposure|external_accounts):' "$config" | tr -s ' ' | paste -sd ';' | sed 's/;/; /g')"
  log="$STATE/logs/$(tr -c 'A-Za-z0-9._-' '_' <<<"$label" | sed 's/_*$//').log"
  before="$(containers)"
  # No test result is reused between tenants; the build cache stays.
  go clean -testcache
  start="$SECONDS"
  echo "::group::$label: $choices"
  code=0
  # The limit is for a tenant that hangs: the longest, offline under every role set, needs 26 minutes, on a slow machine over 30.
  # A failed end-to-end run copies its whole logs and Playwright's test-results next to this log (scripts/ui-e2e.sh).
  E2E_ARTIFACTS="${log%.log}-e2e" timeout --kill-after=30s "${GENERATED_TENANT_TIMEOUT:-45m}" "$BASH" "$SELF" --one "$STATE" "$label" "$config" "$WORK/tenant" "${role_sets[$n]}" 2>&1 | tee "$log" || code="${PIPESTATUS[0]}"
  result=failed
  if [ "$code" -eq 0 ] && [ -f "$STATE/result" ]; then result="$(cat "$STATE/result")"; fi
  # shellcheck disable=SC2015 # the last command runs when a test before it is false, as meant
  [ "$code" -ne 124 ] && [ "$code" -ne 137 ] || echo "--- timed out after ${GENERATED_TENANT_TIMEOUT:-45m}" | tee -a "$log"
  # A container this configuration left running fails it, and does not reach the next one.
  left="$(comm -13 <(echo "$before") <(containers))"
  if [ -n "$left" ]; then
    echo "--- left running: $(docker ps --format '{{.Names}} ({{.Image}})' | paste -sd ' ')" | tee -a "$log"
    # shellcheck disable=SC2086 # one id per word
    docker rm -f $left >/dev/null
    result=failed
  fi
  echo "::endgroup::"
  # Each tenant build leaves a layer holding a Go build cache: without this a batch fills the disk.
  docker image rm -f tenant-api:ci tenant-ui:ci >/dev/null 2>&1 || true
  docker builder prune -af >/dev/null 2>&1 || true
  rm -rf "$WORK/tenant"
  [ "$result" != failed ] || failed=$((failed + 1))
  [ "$result" = failed ] || rm -f "$log"
  echo "$result: $label ($((SECONDS - start)) s)"
  printf '%s\t%s\t%s\t%s\n' "$label" "$choices" "$result" "$((SECONDS - start))" >>"$STATE/results.tsv"
done

total="${#labels[@]}"
full="$(awk -F'\t' '$3 == "passed"' "$STATE/results.tsv" | wc -l)"
same="$(awk -F'\t' '$3 ~ /^same code/' "$STATE/results.tsv" | wc -l)"
{
  echo "### Generated tenants: $total configurations, $full passed in full, $same passed as the same code, $failed failed"
  echo
  echo "| configuration | choices | result | seconds |"
  echo "|---|---|---|---|"
  { awk -F'\t' '$3 == "failed"' "$STATE/results.tsv"; awk -F'\t' '$3 != "failed"' "$STATE/results.tsv"; } |
    awk -F'\t' '{ printf "| %s | %s | %s | %s |\n", $1, $2, $3, $4 }'
} >"$STATE/summary.md"
cat "$STATE/summary.md" >>"${GITHUB_STEP_SUMMARY:-/dev/null}"
echo "$total configurations: $full passed in full, $same passed as the same code, $failed failed"
[ "$failed" -eq 0 ]
