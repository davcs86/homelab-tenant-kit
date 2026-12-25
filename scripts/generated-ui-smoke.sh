#!/usr/bin/env bash
# Kit CI only, on a copy outside git: generated-ui-smoke.sh <copy> [--legacy-roles|--without-member|--renamed-*|--all-role-sets].
# Installs its UI from this checkout's packed packages (Go, pnpm, Chromium); a flag edits roles.yaml, restored at exit.
# --all-role-sets runs the generated role set and then each edited one, installing and checking the UI once. The layout
# specs (LAYOUT_SPECS) and the visual baselines run under the generated and the legacy role set only: they draw the same
# pages under a renamed or missing role (owner decision 2026-12-10, OQ-19). Every other spec runs under every role set.
# A batch (generated-tenants.sh) sets KIT_UI_PACKS to packages already packed, KIT_UI_BROWSERS to a file naming the
# Playwright whose Chromium is installed, and KIT_UI_SKIP_CHECK=1 for a ui/ that already passed pnpm check.
set -euo pipefail

KIT="$(cd "$(dirname "$0")/.." && pwd)"
USAGE="usage: generated-ui-smoke.sh <tenant-dir> [--legacy-roles|--without-member|--renamed-member|--renamed-admin|--all-role-sets]"
TENANT="$(cd "${1:?$USAGE}" && pwd)"
case "${2:-}" in
  "" | --legacy-roles | --without-member | --renamed-member | --renamed-admin) MODES=("${2:-}") ;;
  --all-role-sets) MODES=("" --renamed-admin --renamed-member --without-member --legacy-roles) ;;
  *) echo "$USAGE" >&2; exit 2 ;;
esac

# It rewrites ui/package.json and deletes baselines, so it runs only where git positively says "no repository"
# and no .git entry exists up to /; anything else (git missing, an error) refuses.
outside_git() {
  local dir="$1" answer
  while :; do
    [ ! -e "$dir/.git" ] || return 1
    [ "$dir" != / ] || break
    dir="$(dirname "$dir")"
  done
  command -v git >/dev/null 2>&1 || return 1
  if answer="$(env -u GIT_DIR -u GIT_WORK_TREE git -C "$1" rev-parse --is-inside-work-tree 2>&1)"; then
    return 1
  fi
  grep -q "not a git repository" <<<"$answer"
}
if ! outside_git "$TENANT"; then
  echo "generated-ui-smoke.sh: $TENANT may be in a git work tree; it runs only on a throwaway copy (kit CI)." >&2
  echo "In a tenant repository, run the UI tests with: cd ui && pnpm test:e2e" >&2
  exit 2
fi

# This checkout's packages, in this copy only.
"$BASH" "$KIT/scripts/kit-ui-packages.sh" "$TENANT/ui"

roles="$TENANT/api/acl/roles.yaml"
# The kit's layout specs (Phase 4 Task 7): axe at three widths, touch targets and text, the palette's contrast pairs.
LAYOUT_SPECS=(a11y.spec.ts targets.spec.ts palette.spec.ts)
ASIDE="$TENANT/ui/.layout-specs-aside"

# layout_aside: the layout specs out of e2e/ for a role set that does not run them; each must exist, so a renamed spec
# fails here rather than running nowhere. layout_back puts them back.
layout_aside() {
  local spec
  mkdir "$ASIDE"
  for spec in "${LAYOUT_SPECS[@]}"; do
    [ -f "e2e/$spec" ] || { echo "no e2e/$spec to set aside" >&2; exit 1; }
    mv "e2e/$spec" "$ASIDE/$spec"
  done
}
layout_back() {
  [ -d "$ASIDE" ] || return 0
  mv "$ASIDE"/*.spec.ts e2e/
  rmdir "$ASIDE"
}

# role_set <mode>: the end-to-end and visual tests under the generated role set, or the one the mode edits it into.
role_set() {
  local MODE="$1" LEGACY="" LAYOUT="" E2E_LOG skipped expected first project page views view theme
  [ "$MODE" != --legacy-roles ] || LEGACY=1
  # The generated and the legacy role set run the layout specs and write the visual baselines; the others do not.
  [ -n "$MODE" ] && [ -z "$LEGACY" ] || LAYOUT=1
  # Each mode starts from the generated role set, whatever ran before it.
  cp "$roles" "$roles.generated"
  case "$MODE" in
    --without-member | --renamed-member)
      grep -q '^  member:' "$roles" || { echo "$MODE: $roles has no member role" >&2; exit 1; }
      if [ "$MODE" = --without-member ]; then sed -i -e '/^  member:/,/^[^ ]\|^  [^ ]/{/^  member:/d;/^   /d}' "$roles"; else sed -i 's/^  member:/  viewer:/' "$roles"; fi
      ;;
    --renamed-admin)
      grep -q '^  admin:' "$roles" || { echo "$MODE: $roles has no admin role" >&2; exit 1; }
      sed -i 's/^  admin:/  owner:/' "$roles"
      ;;
  esac
  if [ -n "$LEGACY" ]; then
    sed -e 's/, tenantkit_users:read, tenantkit_users:manage//' -e '/^# Scopes/,$d' "$roles" >"$roles.new"
    mv "$roles.new" "$roles"
    if grep -Eq '^[^#]*tenantkit_users|^scopes:' "$roles"; then echo "--legacy-roles: could not strip $roles" >&2; exit 1; fi
  fi

  [ -n "$LAYOUT" ] || layout_aside
  E2E_LOG="$(mktemp)"
  bash ../scripts/ui-e2e.sh | tee "$E2E_LOG"
  layout_back
  # The full role set skips nothing; the legacy one skips exactly the user-administration and token tests.
  skipped="$(sed -n 's/^SKIPPED \(.*\) -- .*/\1/p' "$E2E_LOG" | sort)"
  rm -f "$E2E_LOG"
  expected=""
  if [ -n "$LEGACY" ]; then
    # The kit's views (e2e/views.ts) that need user administration, then those that need a token: a11y.spec.ts
    # checks each in both themes, targets.spec.ts at a phone's width. With local passwords there are also the pages
    # and sheets that give a user a password, and the roles sheet; with single sign-on the Change single sign-on page
    # and sheet and the Unlink single sign-on dialog. A screen tenantkit.yaml's ui switches off renders neither its
    # views nor its tests (no e2e/admin.spec.ts, no e2e/tokens.spec.ts).
    views=()
    if [ -f e2e/admin.spec.ts ]; then
      views+=("/admin/users" "a user's open row" "/admin/roles")
      if grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml"; then
        views+=("/admin/users/new" "/admin/users/[id]/password" "the Add user sheet" "the Reset password sheet" "the Roles sheet")
      fi
      if [ -d "src/routes/(app)/admin/users/[id]/relink" ]; then
        views+=("/admin/users/[id]/relink" "the Change single sign-on sheet" "the Unlink single sign-on dialog")
      fi
    fi
    [ ! -f e2e/tokens.spec.ts ] || views+=("/account/tokens/new" "the Create token sheet" "the Revoke token dialog")
    expected="$(
      for view in "${views[@]}"; do
        for theme in light dark; do echo "a11y.spec.ts › $theme theme › $view passes axe at 390, 980 and 1280 px"; done
        echo "targets.spec.ts › $view at 390 px: targets 44 × 44 px, text 12 px, no horizontal scroll at 100 and 200 % text"
      done
      if [ -f e2e/admin.spec.ts ]; then
        cat <<'EOF'
admin.spec.ts › disabling the last administrator shows the lock-out and changes nothing
admin.spec.ts › the users page says where people are added only when it cannot add them
EOF
        # Without local passwords there is no user to create, so these tests do not exist.
        if grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml"; then
          cat <<'EOF'
admin.spec.ts › an administrator creates, promotes, disables and enables a user
admin.spec.ts › an answer that comes late moves nobody, and what was typed meanwhile stays
admin.spec.ts › a stored save whose list cannot be loaded keeps the list and its toast
admin.spec.ts › a sheet asks the server each time it opens, also while the list still loads after a save
admin.spec.ts › a list whose load fails right after its data came is back by itself
admin.spec.ts › a refusal about no field is the one alert, in view on a phone on its side, and drawn without JavaScript
admin.spec.ts › a page about another user is saved for the administrator who opened it, and for nobody else
EOF
        fi
      fi
      if [ -d "src/routes/(app)/admin/users/[id]/relink" ]; then
        echo "admin.spec.ts › an administrator changes and unlinks a user's single sign-on, with JavaScript and without"
      fi
      if [ -f e2e/tokens.spec.ts ]; then
        cat <<'EOF'
tokens.spec.ts › a person creates an access token, sees it once, and revokes it
tokens.spec.ts › on its own page Create token leaves the focus on the new token
tokens.spec.ts › Done before the list under the sheet has refreshed still shows the new token in it
tokens.spec.ts › a refusal stays in a sheet that was opened with a query
tokens.spec.ts › a second tap on Create token while the first waits makes one token
tokens.spec.ts › a sheet that cannot open keeps the page and says so, and Try again opens it
tokens.spec.ts › a save after the session ended keeps the sheet, and goes on when the same person is back
tokens.spec.ts › a save after somebody else signed in is not made
tokens.spec.ts › nothing goes into the account of somebody who signed in under an open page
tokens.spec.ts › a save whose answer is lost says so, and the list shows what is stored
tokens.spec.ts › a save past the time limit says that nobody can tell
tokens.spec.ts › without a connection as the button is pressed, nothing was saved
tokens.spec.ts › an answer that comes after the sheet was closed touches no other sheet
EOF
      fi
    )"
    expected="$(sort <<<"$expected")"
  fi
  # Without a role that lacks user administration, the tests that need one skip: single sign-on's, and, where no
  # local account can be the member, the admin test's. A tenant's own role without it (one ui.e2e_role names, say)
  # outlives the member's removal, and then nothing skips.
  if [ "$MODE" = --without-member ] &&
    [ -z "$(sed -n '/^roles:/,/^[^ ]/p' "$roles" | awk '
      /^  [a-z][a-z0-9_.-]*:/ { if (role != "" && !manages) print role; role = $1; manages = 0 }
      /tenantkit_users:manage/ { manages = 1 }
      END { if (role != "" && !manages) print role }')" ]; then
    if grep -Eq '^identity: *\[.*\bsso\b' "$TENANT/tenantkit.yaml"; then
      expected="$(sort <<'EOF'
sso.spec.ts › the provider signs a person in, with a session token the browser did not hold
sso.spec.ts › a callback is spent at its first use: replaying it signs nobody in
sso.spec.ts › a cross-origin POST starts no sign-in and no link, even with the session
sso.spec.ts › single sign-on returns to the page asked for, and never leaves the app
EOF
)"
      if grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml"; then
        # Under external_accounts existing that first sign-in is refused rather than asked to link.
        first="asks to link"
        ! grep -Eq '^external_accounts: *existing\b' "$TENANT/tenantkit.yaml" || first="is refused"
        expected="$(sort <<EOF
$expected
sso.spec.ts › a first sign-in under a local username creates nothing and $first
sso.spec.ts › linking asks the provider for a fresh sign-in and attaches it to the signed-in user
EOF
)"
      fi
    fi
    if ! grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml" && [ -f e2e/admin.spec.ts ]; then
      expected="$(sort <<EOF
$expected
admin.spec.ts › without the permission there is no admin navigation and the pages answer 403
EOF
)"
    fi
    if ! grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml" && [ -f e2e/tokens.spec.ts ]; then
      expected="$(sort <<EOF
$expected
tokens.spec.ts › a save after somebody else signed in is not made
tokens.spec.ts › nothing goes into the account of somebody who signed in under an open page
EOF
)"
    fi
    # The offline sample's tests that sign a second person in, the member, where no local account can be one.
    if ! grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml" && [ -f e2e/offline-items.spec.ts ]; then
      expected="$(sort <<EOF
$expected
offline-items.spec.ts › a refusal whose identity record cannot be removed still opens nothing of the first person's, and sends once
offline-items.spec.ts › after such a refusal the first person's cached identity opens nothing, online or off
offline-items.spec.ts › an upload refused as another person's ends the first person's store on the page, whoever can be asked
offline-items.spec.ts › another person signs in from the status link: their own store, and the first person's change waits for them
offline-items.spec.ts › another person signs in in a second tab: the first tab leaves the first person's store
offline-items.spec.ts › the identity cached for one person never opens their store on a page rendered for another
EOF
)"
    fi
    expected="$(sed '/^$/d' <<<"$expected")"
  fi
  # An app from before v1.7.0, or with sections of its own only, does not list the kit's section of signed-in devices.
  if [ -f e2e/devices.spec.ts ] && ! grep -q devicesSection src/lib/slots/account.ts; then
    expected="$(sort <<EOF | sed '/^$/d'
$expected
devices.spec.ts › Account lists the signed-in devices, and signing one out ends that session only
devices.spec.ts › a double tap on Sign out does not sign out the device whose row takes its place
devices.spec.ts › signing out a device whose session is over already says that it is signed out
devices.spec.ts › without JavaScript a device is signed out, and all others once the page has asked
EOF
)"
  fi
  if [ "$skipped" != "$expected" ]; then
    echo "skipped tests differ from what this role set allows:" >&2
    diff <(echo "$expected") <(echo "$skipped") >&2 || true
    exit 1
  fi

  if [ -z "$LAYOUT" ]; then
    mv -f "$roles.generated" "$roles"
    echo "PASS $MODE: the UI passes its end-to-end tests (layout specs and visual baselines: the generated and legacy role sets)"
    return
  fi
  # No baselines ship with the kit: writing them once proves the visual configuration runs.
  bash ../scripts/ui-e2e.sh visual --update-snapshots
  for project in light dark desktop-light desktop-dark phone-light phone-dark; do
    for page in login home account; do
      [ -s "e2e/visual/__screenshots__/$project/$page.png" ] || { echo "no $project/$page.png baseline" >&2; exit 1; }
    done
  done
  rm -rf e2e/visual/__screenshots__
  mv -f "$roles.generated" "$roles"
  echo "PASS ${MODE:-the generated role set}: the UI passes its end-to-end tests and writes visual baselines"
}
# A run that stops partway leaves the generated role set and every spec in e2e/.
trap '[ ! -f "$roles.generated" ] || mv -f "$roles.generated" "$roles"; [ ! -d "$ASIDE" ] || { mv "$ASIDE"/*.spec.ts "$TENANT/ui/e2e/" && rmdir "$ASIDE"; }' EXIT

cd "$TENANT/ui"
pnpm install --no-frozen-lockfile
# Chromium and its system packages: once per Playwright version where a batch keeps count, else at every run.
if [ -z "${PW_CHROMIUM:-}" ]; then
  playwright="$(pnpm exec playwright --version)"
  if [ -z "${KIT_UI_BROWSERS:-}" ] || [ "$(cat "$KIT_UI_BROWSERS" 2>/dev/null)" != "$playwright" ]; then
    # On a GitHub-hosted runner an unrelated third-party apt source failing must not fail the job.
    "$KIT/scripts/ci-apt-ubuntu-only.sh"
    pnpm exec playwright install --with-deps chromium
    [ -z "${KIT_UI_BROWSERS:-}" ] || echo "$playwright" >"$KIT_UI_BROWSERS"
  fi
fi
[ -n "${KIT_UI_SKIP_CHECK:-}" ] || pnpm check
for mode in "${MODES[@]}"; do
  role_set "$mode"
done
echo "PASS the generated UI builds, passes its end-to-end tests and writes visual baselines"
