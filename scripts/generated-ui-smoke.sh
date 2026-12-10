#!/usr/bin/env bash
# Kit CI only, on a copy outside git: generated-ui-smoke.sh <copy> [--legacy-roles|--without-member|--renamed-*|--all-role-sets].
# Installs its UI from this checkout's packed packages (Go, pnpm, Chromium); a flag edits roles.yaml, restored at exit.
# --all-role-sets runs the generated role set and then each edited one, installing and checking the UI once.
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
PACKS="$TENANT/ui/.kit-packages"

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

mkdir -p "$PACKS"
if [ -n "${KIT_UI_PACKS:-}" ]; then
  cp "$KIT_UI_PACKS"/*.tgz "$PACKS/"
else
  (cd "$KIT/ui" && pnpm install --frozen-lockfile && pnpm build)
  for pkg in tenant-kit-server tenant-kit-ui; do
    (cd "$KIT/ui/packages/$pkg" && pnpm pack --pack-destination "$PACKS")
  done
fi

# Only this copy carries the override; the generated package.json pins the published version.
node - "$TENANT/ui/package.json" "$PACKS" <<'JS'
const fs = require('node:fs');
const [file, packs] = process.argv.slice(2);
const pkg = JSON.parse(fs.readFileSync(file, 'utf8'));
const overrides = {};
for (const tgz of fs.readdirSync(packs)) {
	const name = '@hom3lab/' + tgz.replace(/^hom3lab-/, '').replace(/-\d+\.\d+\.\d+.*\.tgz$/, '');
	overrides[name] = `file:.kit-packages/${tgz}`;
}
pkg.pnpm = { ...pkg.pnpm, overrides };
fs.writeFileSync(file, JSON.stringify(pkg, null, '\t') + '\n');
JS

roles="$TENANT/api/acl/roles.yaml"

# role_set <mode>: the end-to-end and visual tests under the generated role set, or the one the mode edits it into.
role_set() {
  local MODE="$1" LEGACY="" E2E_LOG skipped expected first project page views view theme
  [ "$MODE" != --legacy-roles ] || LEGACY=1
  # Each mode starts from the generated role set, whatever ran before it.
  cp "$roles" "$roles.generated"
  case "$MODE" in
    --without-member | --renamed-member)
      grep -q '^  member:' "$roles" || { echo "$MODE: $roles has no member role" >&2; exit 1; }
      if [ "$MODE" = --without-member ]; then sed -i '/^  member:/d' "$roles"; else sed -i 's/^  member:/  viewer:/' "$roles"; fi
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

  E2E_LOG="$(mktemp)"
  bash ../scripts/ui-e2e.sh | tee "$E2E_LOG"
  # The full role set skips nothing; the legacy one skips exactly the user-administration and token tests.
  skipped="$(sed -n 's/^SKIPPED \(.*\) -- .*/\1/p' "$E2E_LOG" | sort)"
  rm -f "$E2E_LOG"
  expected=""
  if [ -n "$LEGACY" ]; then
    # The kit's views (e2e/views.ts) that need user administration, then the one that needs a token: a11y.spec.ts
    # checks each in both themes, targets.spec.ts at a phone's width. With local passwords there are also the pages
    # and sheets that give a user a password, and the roles sheet.
    views=("/admin/users" "/admin/roles")
    if grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml"; then
      views+=("/admin/users/new" "/admin/users/[id]/password" "the Add user sheet" "the Reset password sheet" "the Roles sheet")
    fi
    views+=("the Revoke token dialog")
    expected="$(
      for view in "${views[@]}"; do
        for theme in light dark; do echo "a11y.spec.ts › $theme theme › $view passes axe at 390, 980 and 1280 px"; done
        echo "targets.spec.ts › $view at 390 px: targets 44 × 44 px, text 12 px, no horizontal scroll at 100 and 200 % text"
      done
      cat <<'EOF'
admin.spec.ts › an administrator creates, promotes, disables and enables a user
admin.spec.ts › disabling the last administrator shows the lock-out and changes nothing
tokens.spec.ts › a person creates an access token, sees it once, and revokes it
EOF
    )"
    # Without local passwords there is no user to create, so that test does not exist.
    if ! grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml"; then
      expected="$(grep -v 'creates, promotes' <<<"$expected")"
    fi
    expected="$(sort <<<"$expected")"
  fi
  # Without a role that lacks user administration, the tests that need one skip: single sign-on's, and, where no
  # local account can be the member, the admin test's.
  if [ "$MODE" = --without-member ]; then
    if grep -Eq '^identity: *\[.*\bsso\b' "$TENANT/tenantkit.yaml"; then
      expected="$(sort <<'EOF'
sso.spec.ts › the provider signs a person in, with a session token the browser did not hold
sso.spec.ts › a callback is spent at its first use: replaying it signs nobody in
sso.spec.ts › a cross-origin POST starts no sign-in and no link, even with the session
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
    if ! grep -Eq '^identity: *\[.*\blocal\b' "$TENANT/tenantkit.yaml"; then
      expected="$(sort <<EOF
$expected
admin.spec.ts › without the permission there is no admin navigation and the pages answer 403
EOF
)"
    fi
    expected="$(sed '/^$/d' <<<"$expected")"
  fi
  if [ "$skipped" != "$expected" ]; then
    echo "skipped tests differ from what this role set allows:" >&2
    diff <(echo "$expected") <(echo "$skipped") >&2 || true
    exit 1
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
# A run that stops partway leaves the generated role set.
trap '[ ! -f "$roles.generated" ] || mv -f "$roles.generated" "$roles"' EXIT

cd "$TENANT/ui"
pnpm install --no-frozen-lockfile
# Chromium and its system packages: once per Playwright version where a batch keeps count, else at every run.
if [ -z "${PW_CHROMIUM:-}" ]; then
  playwright="$(pnpm exec playwright --version)"
  if [ -z "${KIT_UI_BROWSERS:-}" ] || [ "$(cat "$KIT_UI_BROWSERS" 2>/dev/null)" != "$playwright" ]; then
    pnpm exec playwright install --with-deps chromium
    [ -z "${KIT_UI_BROWSERS:-}" ] || echo "$playwright" >"$KIT_UI_BROWSERS"
  fi
fi
[ -n "${KIT_UI_SKIP_CHECK:-}" ] || pnpm check
for mode in "${MODES[@]}"; do
  role_set "$mode"
done
echo "PASS the generated UI builds, passes its end-to-end tests and writes visual baselines"
