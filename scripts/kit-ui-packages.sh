#!/usr/bin/env bash
# Kit CI only: kit-ui-packages.sh <ui-dir> points a throwaway copy of a tenant's ui/ at this checkout's kit packages:
# it packs them into <ui-dir>/.kit-packages (or copies the ones KIT_UI_PACKS names, packed already) and overrides
# the published versions in that copy's package.json. Its callers (generated-ui-smoke.sh, reference-tenant.sh) refuse
# anything but a copy first.
set -euo pipefail

KIT="$(cd "$(dirname "$0")/.." && pwd)"
UI="$(cd "${1:?usage: kit-ui-packages.sh <ui-dir>}" && pwd)"
PACKS="$UI/.kit-packages"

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
node - "$UI/package.json" "$PACKS" <<'JS'
const fs = require('node:fs');
const [file, packs] = process.argv.slice(2);
const pkg = JSON.parse(fs.readFileSync(file, 'utf8'));
// Keep the tenant's own overrides (the generated package.json pins acorn); add the kit packages over them.
const overrides = { ...(pkg.pnpm?.overrides ?? {}) };
for (const tgz of fs.readdirSync(packs)) {
	const name = '@hom3lab/' + tgz.replace(/^hom3lab-/, '').replace(/-\d+\.\d+\.\d+.*\.tgz$/, '');
	overrides[name] = `file:.kit-packages/${tgz}`;
}
pkg.pnpm = { ...pkg.pnpm, overrides };
fs.writeFileSync(file, JSON.stringify(pkg, null, '\t') + '\n');
JS
