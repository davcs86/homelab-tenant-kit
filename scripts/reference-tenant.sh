#!/usr/bin/env bash
# Kit CI: the reference tenant (testdata/reference/README.md).
#   reference-tenant.sh [--update] [--palette <css>] [--baselines <dir>] [--tolerance <ratio>] [--pages <list>]
# generates testdata/configs/api-ui-local-sso.yaml with this checkout's kit into a temporary directory outside git,
# lays testdata/reference/overlay over it (tenant-owned pages only: a kit-owned path is refused), runs tenantkit check
# and pnpm check, starts the API and the UI as the tenant's ui-e2e.sh does, with ref-admin and ref-member, and compares
# every state of every reference page with its baseline, at zero differing pixels, in the Chromium of the pinned
# Playwright image; axe runs on every state. --update writes the baselines instead: run by hand, never by CI.
#   --palette <css>    replaces the tenant's palette block (layout.css after its imports) with <css>
#   --baselines <dir>  compares with (or writes) <dir>/<project>/<page>/<NN-state>.png; testdata/reference/baselines
#   --tolerance <r>    lets that share of each image's pixels differ (0 to 1); 0 by default
#   --pages <a,b>      only these pages (the names of testdata/reference/e2e/<page>.visual.spec.ts)
# --palette with --baselines is a palette proof (testdata/reference/README.md, "The palette proof"): another product's
# own baselines, with its palette, at its own frame sizes and its own tolerance. Each page renders once per baseline,
# in a viewport of the size its PNG header gives, showing the app name <dir>/app-name holds; and it is compared as
# that product compares it, at --tolerance (required) as maxDiffPixelRatio with Playwright's default per-pixel
# threshold, and never written. Every other run, --palette alone included, compares each pixel exactly (threshold 0).
# With --palette, the tenant's own e2e/palette.spec.ts also runs, at each width, both themes in each.
# Needs Go, Node, pnpm, Docker, and the plugins tenantkit generates with (TENANTKIT_CODEGEN=local) or its codegen
# image. REFERENCE_WORK=<dir> builds the copy there and reuses it on the next run (reference-tenant-test.sh);
# REFERENCE_OVERLAY=<dir> lays another overlay (the self-test's refusal).
set -euo pipefail

KIT="$(cd "$(dirname "$0")/.." && pwd)"
REF="$KIT/testdata/reference"
CONFIG="$KIT/testdata/configs/api-ui-local-sso.yaml"
# mcr.microsoft.com/playwright:v1.65.1-noble, the linux/amd64 image of its index
# sha256:1507cbfc550a63a6b7396791ca4f00df17beb56342d2447b3f106c306f525579 (read 2026-12-10): pinned to the one
# platform, so every machine renders with the same Chromium build, under emulation if it must.
PLAYWRIGHT_IMAGE="mcr.microsoft.com/playwright:v1.65.1-noble@sha256:766137e2d9caad4744187e53cdc89320ba6f2eb57cff097374020944b44dd0a9"
PLAYWRIGHT_VERSION="1.65.1"
# OQ-4: the baselines live in git without LFS, within this many bytes.
BUDGET=10000000
USAGE="usage: reference-tenant.sh [--update] [--palette <css>] [--baselines <dir>] [--tolerance <ratio>] [--pages <list>]"

refuse() {
  echo "reference-tenant.sh: $*" >&2
  echo "$USAGE" >&2
  exit 2
}

# --- Arguments, all checked before anything is built. ---
UPDATE="" PALETTE="" BASELINES="$REF/baselines" BASELINES_GIVEN="" TOLERANCE=0 TOLERANCE_GIVEN="" PAGES=""
while [ $# -gt 0 ]; do
  case "$1" in
    --update) UPDATE=1; shift ;;
    --palette | --baselines | --tolerance | --pages)
      # shellcheck disable=SC2015 # the last command runs when a test before it is false, as meant
      [ $# -ge 2 ] && [ -n "$2" ] || refuse "$1 needs a value"
      case "$1" in
        --palette) PALETTE="$2" ;;
        --baselines) BASELINES="$2" BASELINES_GIVEN=1 ;;
        --tolerance) TOLERANCE="$2" TOLERANCE_GIVEN=1 ;;
        --pages) PAGES="$2" ;;
      esac
      shift 2
      ;;
    *) refuse "unknown argument $1" ;;
  esac
done
[[ "$TOLERANCE" =~ ^(0(\.[0-9]+)?|1(\.0+)?)$ ]] || refuse "--tolerance $TOLERANCE is not a ratio from 0 to 1"
if [ -n "$UPDATE" ]; then
  [ -z "${CI:-}" ] || refuse "--update writes baselines and is run by hand, never by CI"
  [ -z "$TOLERANCE_GIVEN" ] || refuse "--update writes baselines; a tolerance is for a comparison"
fi
if [ -n "$PALETTE" ]; then
  [ -f "$PALETTE" ] || refuse "--palette $PALETTE: no such file"
  PALETTE="$(cd "$(dirname "$PALETTE")" && pwd)/$(basename "$PALETTE")"
fi
[ -d "$(dirname "$BASELINES")" ] || refuse "--baselines $BASELINES: no such parent directory"
BASELINES="$(cd "$(dirname "$BASELINES")" && pwd)/$(basename "$BASELINES")"
mapfile -t KNOWN < <(cd "$REF/e2e" && find . -maxdepth 1 -name '*.visual.spec.ts' | sed 's|^\./||; s|\.visual\.spec\.ts$||' | sort)
if [ -z "$PAGES" ]; then
  SELECTED=("${KNOWN[@]}")
else
  IFS=, read -r -a SELECTED <<<"$PAGES"
  for p in "${SELECTED[@]}"; do
    printf '%s\n' "${KNOWN[@]}" | grep -xF -- "$p" >/dev/null || refuse "--pages: no page $p; the pages are ${KNOWN[*]}"
  done
fi
[ -n "$UPDATE" ] || [ -d "$BASELINES" ] || refuse "--baselines $BASELINES: no such directory (write it with --update)"
# A palette proof: its product's baselines, as that product compares them (README, "The palette proof").
PROOF=""
APP_NAME=""
if [ -n "$PALETTE" ] && [ -n "$BASELINES_GIVEN" ]; then
  PROOF=1
  [ -z "$UPDATE" ] || refuse "--update with --palette and --baselines: a palette proof's baselines are its product's, copied as they are, never written"
  [ -n "$TOLERANCE_GIVEN" ] || refuse "--palette with --baselines is a palette proof: give its product's own --tolerance"
  [ -f "$BASELINES/app-name" ] || refuse "--baselines $BASELINES: no app-name (the app name its baselines show)"
  APP_NAME="$(head -n 1 "$BASELINES/app-name")"
  [ -n "$APP_NAME" ] || refuse "--baselines $BASELINES: app-name is empty"
  for p in "${SELECTED[@]}"; do
    compgen -G "$BASELINES/*/$p/*.png" >/dev/null || refuse "--pages: $BASELINES holds no baseline of page $p"
  done
fi
OVERLAY="${REFERENCE_OVERLAY:-$REF/overlay}"
[ -d "$OVERLAY" ] || refuse "no overlay at $OVERLAY"

# --- The copy: generated once per work directory. ---
if [ -n "${REFERENCE_WORK:-}" ]; then
  WORK="$(cd "$REFERENCE_WORK" && pwd)"
  KEEP=1
else
  WORK="$(mktemp -d "${TMPDIR:-/tmp}/reference-tenant-XXXXXX")"
  KEEP=""
fi
TENANT="$WORK/tenant"
RUN="$WORK/run"
CONTAINER=""
PIDS=()
cleanup() {
  local code=$? pid
  [ -z "$CONTAINER" ] || docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  for pid in "${PIDS[@]}"; do kill "$pid" 2>/dev/null || true; done
  if [ "$code" -ne 0 ] && [ -d "$RUN" ]; then
    for log in "$RUN"/*.log; do [ -f "$log" ] && { echo "== $log" >&2; tail -n 40 "$log" >&2; }; done
  fi
  [ -n "$KEEP" ] || rm -rf "$WORK"
}
trap cleanup EXIT
export PATH="$WORK/bin:$PATH"

# lay <from> <to>: copies the plain files under <from> into <to>, refusing a path the kit owns in the copy (its
# tenantkit.sum, and tenantkit.yaml and tenantkit.sum themselves), or one under such a path, or a link.
lay() {
  local from="$1" to="$2" rel at owned
  owned="$({ sed -n 's/^[0-9a-f]\{64\}  //p' "$TENANT/tenantkit.sum"; printf '%s\n' tenantkit.sum tenantkit.yaml; } | sort -u)"
  while IFS= read -r -d '' rel; do
    rel="${rel#./}"
    # shellcheck disable=SC2015 # the last command runs when a test before it is false, as meant
    [ -f "$from/$rel" ] && [ ! -L "$from/$rel" ] || refuse "the overlay holds plain files only: $rel"
    at="$to/$rel"
    while [ "$at" != "$TENANT" ] && [ "$at" != / ]; do
      ! grep -qxF -- "${at#"$TENANT"/}" <<<"$owned" || refuse "the overlay touches $rel, under the kit-owned ${at#"$TENANT"/}"
      at="$(dirname "$at")"
    done
  done < <(cd "$from" && find . ! -type d -print0)
  cp -R "$from/." "$to/"
}

if [ ! -f "$WORK/ready" ]; then
  echo "== the reference tenant: $(basename "$CONFIG") with this checkout's kit, in $WORK"
  rm -rf "$TENANT" "${WORK:?}/bin" "${WORK:?}/harness"
  mkdir -p "$WORK/bin"
  go -C "$KIT/go" build -o "$WORK/bin/tenantkit" ./cmd/tenantkit
  go -C "$KIT/go" build -o "$WORK/bin/protoc-gen-tenantkit" ./cmd/protoc-gen-tenantkit
  tenantkit new --config "$CONFIG" --kit-path "$KIT/go" "$TENANT"
  lay "$OVERLAY" "$TENANT"
  # The comparison itself: in the copy only, beside the tenant's own end-to-end tests.
  mkdir -p "$WORK/harness/ui/e2e/reference"
  cp "$REF"/e2e/*.ts "$WORK/harness/ui/e2e/reference/"
  cp "$REF/playwright.reference.config.ts" "$REF/playwright.palette.config.ts" "$WORK/harness/ui/"
  lay "$WORK/harness" "$TENANT"
  (cd "$TENANT" && go tool tenantkit check)
  cp "$TENANT/ui/src/routes/layout.css" "$WORK/layout.css.generated"
  "$BASH" "$KIT/scripts/kit-ui-packages.sh" "$TENANT/ui"
  (cd "$TENANT/ui" && pnpm install --no-frozen-lockfile && pnpm check)
  name="$(sed -n 's/^name: *//p' "$TENANT/tenantkit.yaml")"
  go -C "$TENANT" build -o "$WORK/api" "./api/cmd/$name-api"
  touch "$WORK/ready"
fi

# --- This run: the palette, the build, the API and the UI, the browser. ---
cp "$WORK/layout.css.generated" "$TENANT/ui/src/routes/layout.css"
if [ -n "$PALETTE" ]; then
  { grep '^@import' "$WORK/layout.css.generated"; echo; cat "$PALETTE"; } >"$TENANT/ui/src/routes/layout.css"
fi
rm -rf "$RUN"
mkdir -p "$RUN/data"
echo "== build the UI${PALETTE:+ with the palette $PALETTE}"
(cd "$TENANT/ui" && pnpm build) >"$RUN/build.log" 2>&1

random() { head -c "$1" /dev/urandom | od -An -tx1 | tr -d ' \n'; }
wait_for() {
  local _
  for _ in $(seq 1 "${2:-60}"); do
    if curl -fsS "$1" >/dev/null 2>&1; then return 0; fi
    sleep 0.5
  done
  echo "no 200 from $1" >&2
  return 1
}

# As the tenant's scripts/ui-e2e.sh starts them: its API address, the stub OpenID provider, the API, the UI.
API_URL="$(sed -n 's/^API_URL="\(.*\)"$/\1/p' "$TENANT/scripts/ui-e2e.sh")"
[ -n "$API_URL" ] || { echo "reference-tenant.sh: no API_URL in the tenant's scripts/ui-e2e.sh" >&2; exit 1; }
UI_PORT="${REFERENCE_UI_PORT:-13100}"
ORIGIN="http://localhost:$UI_PORT"
export E2E_OIDC_ISSUER="http://127.0.0.1:${REFERENCE_ISSUER_PORT:-13101}"
E2E_OIDC_CLIENT_ID="ref-$(random 4)"
E2E_OIDC_CLIENT_SECRET="$(random 24)"
export E2E_OIDC_CLIENT_ID E2E_OIDC_CLIENT_SECRET
(cd "$TENANT" && exec node ui/e2e/stub-issuer.ts) >"$RUN/issuer.log" 2>&1 &
PIDS+=($!)
wait_for "$E2E_OIDC_ISSUER/healthz"

# ref-admin holds the role that manages users, ref-member one that does not; both have random passwords.
export DATA_DIR="$RUN/data"
roles="$("$WORK/api" admin roles | grep -v '^{' | tail -n +2)"
manages='(^|,)tenantkit_users:manage(,|$)'
ADMIN_ROLE="$(awk -v m="$manages" '$2 ~ m { print $1; exit }' <<<"$roles")"
MEMBER_ROLE="$(awk -v m="$manages" '$2 !~ m { print $1; exit }' <<<"$roles")"
# shellcheck disable=SC2015 # the last command runs when a test before it is false, as meant
[ -n "$ADMIN_ROLE" ] && [ -n "$MEMBER_ROLE" ] || { echo "reference-tenant.sh: roles.yaml lacks an admin or a member role" >&2; exit 1; }
REFERENCE_ADMIN_PASSWORD="$(random 16)"
REFERENCE_MEMBER_PASSWORD="$(random 16)"
export REFERENCE_ADMIN_PASSWORD REFERENCE_MEMBER_PASSWORD
printf '%s\n' "$REFERENCE_ADMIN_PASSWORD" | "$WORK/api" admin create ref-admin --role "$ADMIN_ROLE" >/dev/null
printf '%s\n' "$REFERENCE_MEMBER_PASSWORD" | "$WORK/api" admin create ref-member --role "$MEMBER_ROLE" >/dev/null

TOKEN="$(random 24)"
export OIDC_ISSUER="$E2E_OIDC_ISSUER"
INTERNAL_API_TOKEN="$TOKEN" "$WORK/api" serve >"$RUN/api.log" 2>&1 &
PIDS+=($!)
wait_for "$API_URL/healthz"
PORT="$UI_PORT" ORIGIN="$ORIGIN" API_BASE_URL="$API_URL" INTERNAL_API_TOKEN="$TOKEN" \
  ADDRESS_HEADER=x-forwarded-for XFF_DEPTH=1 \
  OIDC_CLIENT_ID="$E2E_OIDC_CLIENT_ID" OIDC_CLIENT_SECRET="$E2E_OIDC_CLIENT_SECRET" SESSION_SEAL_KEY="$(random 24)" \
  node "$TENANT/ui/build" >"$RUN/ui.log" 2>&1 &
PIDS+=($!)
wait_for "$ORIGIN/healthz"

echo "== the browser: Playwright $PLAYWRIGHT_VERSION's run-server in $PLAYWRIGHT_IMAGE"
# Published on this machine's loopback only; --unsafe lets the comparison's own Chromium arguments through
# (playwright.reference.config.ts).
CONTAINER="reference-browser-$(random 4)"
"$KIT/scripts/docker-pull.sh" --platform linux/amd64 "$PLAYWRIGHT_IMAGE"
docker run -d --rm --init --name "$CONTAINER" --platform linux/amd64 --ipc=host --user pwuser --workdir /home/pwuser \
  -p 127.0.0.1::3000 "$PLAYWRIGHT_IMAGE" \
  npx -y "playwright@$PLAYWRIGHT_VERSION" run-server --port 3000 --host 0.0.0.0 --unsafe >/dev/null
WS_PORT="$(docker port "$CONTAINER" 3000/tcp | head -n 1 | sed 's/.*://')"
for _ in $(seq 1 240); do
  if docker logs "$CONTAINER" 2>&1 | grep 'Listening on' >/dev/null; then break; fi
  docker inspect "$CONTAINER" >/dev/null 2>&1 || { echo "reference-tenant.sh: the browser container stopped" >&2; exit 1; }
  sleep 0.5
done
docker logs "$CONTAINER" 2>&1 | grep 'Listening on' >/dev/null || {
  docker logs "$CONTAINER" >&2
  echo "reference-tenant.sh: run-server did not start within 120 s" >&2
  exit 1
}

# --- The comparison, or with --update the baselines. ---
specs=()
if [ -n "$PROOF" ]; then
  # One spec renders every selected page once per baseline of the proof (REFERENCE_PAGES).
  specs=(e2e/reference/proof.spec.ts)
else
  for p in "${SELECTED[@]}"; do specs+=("e2e/reference/$p.visual.spec.ts"); done
fi
if [ -n "$UPDATE" ]; then
  # Each selected page's states are written afresh, so a state no spec captures any more goes with them.
  for p in "${SELECTED[@]}"; do rm -rf "${BASELINES:?}"/*/"$p"; done
  mkdir -p "$BASELINES"
fi
: >"$RUN/seen"
: >"$RUN/diffs"
: >"$RUN/ratios"
start="$SECONDS"
code=0
(
  cd "$TENANT/ui"
  REFERENCE_WS="ws://127.0.0.1:$WS_PORT/" REFERENCE_ORIGIN="$ORIGIN" REFERENCE_BASELINES="$BASELINES" \
    REFERENCE_TOLERANCE="$TOLERANCE" REFERENCE_UPDATE="${UPDATE:+1}" REFERENCE_RESULTS="$RUN/results" \
    REFERENCE_SEEN="$RUN/seen" REFERENCE_DIFFS="$RUN/diffs" REFERENCE_RATIOS="$RUN/ratios" \
    REFERENCE_PROOF="$PROOF" REFERENCE_PAGES="$(IFS=,; echo "${SELECTED[*]}")" REFERENCE_APP_NAME="$APP_NAME" \
    pnpm exec playwright test -c playwright.reference.config.ts "${specs[@]}"
) || code=$?
echo "== the browser's run took $((SECONDS - start)) s"
if [ -n "$PALETTE" ]; then
  # The tenant's own palette check on this palette: every fixed token the kit's, every contrast pair at WCAG AA, in
  # both themes, at each width. env.ts requires its accounts at import; palette.spec.ts reads only the origin.
  echo "== the tenant's e2e/palette.spec.ts with the palette $PALETTE"
  (
    cd "$TENANT/ui"
    REFERENCE_WS="ws://127.0.0.1:$WS_PORT/" REFERENCE_ORIGIN="$ORIGIN" REFERENCE_RESULTS="$RUN/palette-results" \
      E2E_ORIGIN="$ORIGIN" E2E_ROLES_READ=1 E2E_PERSON_ROLE="$ADMIN_ROLE" E2E_MEMBER_ROLE="$MEMBER_ROLE" \
      E2E_USERNAME=ref-admin E2E_PASSWORD="$REFERENCE_ADMIN_PASSWORD" \
      E2E_CHANGER_USERNAME=ref-member E2E_CHANGER_PASSWORD="$REFERENCE_MEMBER_PASSWORD" \
      E2E_MEMBER_USERNAME=ref-member E2E_MEMBER_PASSWORD="$REFERENCE_MEMBER_PASSWORD" \
      E2E_LINKER_USERNAME=ref-member E2E_LINKER_PASSWORD="$REFERENCE_MEMBER_PASSWORD" \
      E2E_LINKED_USERNAME=ref-member E2E_LINKED_SUBJECT=ref-member-sub \
      E2E_UNLINK_USERNAME=ref-member E2E_UNLINK_PLAIN_USERNAME=ref-member \
      pnpm exec playwright test -c playwright.palette.config.ts
  ) || { code=1; echo "the palette fails the tenant's e2e/palette.spec.ts (above)" >&2; }
fi

# The baselines of the selected pages: every one compared (none left over from a state that is gone), and their size.
mapfile -t files < <(for p in "${SELECTED[@]}"; do
  find "$BASELINES" -mindepth 3 -maxdepth 3 -path "$BASELINES/*/$p/*" -name '*.png'
done | sed "s|^$BASELINES/||" | sort)
stale="$(comm -23 <(printf '%s\n' "${files[@]}" | sed '/^$/d') <(sort -u "$RUN/seen"))"
if [ -n "$stale" ]; then
  echo "baselines no state captured (a state was renamed or removed: run --update):" >&2
  while IFS= read -r f; do echo "  $f" >&2; done <<<"$stale"
  code=1
fi
bytes="$(find "$BASELINES" -type f -name '*.png' -printf '%s\n' | awk '{ s += $1 } END { print s + 0 }')"
count="$(find "$BASELINES" -type f -name '*.png' | wc -l)"
echo "baselines: $count PNGs, $bytes bytes in $BASELINES (budget $BUDGET)"
if [ "$bytes" -gt "$BUDGET" ]; then
  echo "the baselines exceed the $BUDGET-byte budget (OQ-4)" >&2
  code=1
fi
if [ -n "$PROOF" ] && [ -s "$RUN/ratios" ]; then
  # Each baseline's measured share of differing pixels, as its product counts them (threshold 0.2), and the verdict.
  echo "palette proof, the share of pixels that differ (tolerance $TOLERANCE):"
  sort "$RUN/ratios" | sed 's|^|  |'
fi
if [ -s "$RUN/diffs" ]; then
  echo "baselines that differ:" >&2
  sort -u "$RUN/diffs" | sed "s|^|  differs: $BASELINES/|" >&2
fi
if [ "$code" -ne 0 ]; then
  echo "FAIL the reference tenant (see above; the actual and diff images are in $RUN/results while $WORK is kept)" >&2
  exit 1
fi
if [ -n "$UPDATE" ]; then
  echo "PASS wrote $(sort -u "$RUN/seen" | wc -l) baselines; look at each before committing them"
else
  if [ -n "$PROOF" ]; then
    within="within its product's tolerance of $TOLERANCE (maxDiffPixelRatio, per-pixel threshold 0.2)"
  elif [ "$TOLERANCE_GIVEN" ]; then within="within a tolerance of $TOLERANCE"; else within="with zero differing pixels"; fi
  echo "PASS $(sort -u "$RUN/seen" | wc -l) states match their baselines $within${PALETTE:+ (palette $PALETTE)}"
fi
