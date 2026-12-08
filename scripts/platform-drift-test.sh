#!/usr/bin/env bash
# Exercises platform-drift.sh against a fake gh that applies the script's own --jq to fixture releases.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/kit/scripts" "$work/kit/go/scaffold/edgeschema"
cp "$here/platform-drift.sh" "$work/kit/scripts/"

cat >"$work/bin/gh" <<'EOF2'
#!/usr/bin/env bash
if [ -n "${FAKE_GH_FAIL:-}" ]; then echo "HTTP 500" >&2; exit 1; fi
url="$2" jq_expr="$4"
case "$url" in
  */releases*) jq -r "$jq_expr" <<<"$FAKE_RELEASES" ;;
  */contents/*)
    file="${url#*/contents/}" file="${file%%\?*}" ref="${url##*ref=}"
    if [ "$ref" != v1.0.0 ] && [[ " ${FAKE_CHANGED:-} " == *" $file "* ]]; then echo new; else echo old; fi ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac
EOF2
chmod +x "$work/bin/gh"
export PATH="$work/bin:$PATH"

rel() { printf '{"tag_name": "%s", "draft": %s, "prerelease": %s}' "$1" "${2:-false}" "${3:-false}"; }
source_at() { printf 'a verbatim copy\nfrom github.com/example/platform at release %s (commit 0). Replace it.\n' "$1" >"$work/kit/go/scaffold/edgeschema/SOURCE"; }

failures=0
# expect <case> <exit status> <text the output must hold>
expect() {
  local name="$1" want="$2" text="$3" got=0
  "$work/kit/scripts/platform-drift.sh" >"$work/out" 2>&1 || got=$?
  if [ "$got" != "$want" ]; then
    echo "FAIL: $name: exit $got, want $want"; cat "$work/out"; failures=$((failures + 1))
  elif ! grep -qF -- "$text" "$work/out"; then
    echo "FAIL: $name: output lacks: $text"; cat "$work/out"; failures=$((failures + 1))
  else
    echo "PASS: $name"
  fi
}

source_at v1.0.0
FAKE_RELEASES="[$(rel v1.0.0)]"
export FAKE_RELEASES
expect "the pinned release is the newest" 0 "v1.0.0, its newest release"
FAKE_RELEASES="[$(rel v1.10.0), $(rel v1.9.0), $(rel v1.0.0)]" expect "newer, nothing mirrored changed: passes, says so" 0 "v1.10.0 changes nothing"
FAKE_RELEASES="[$(rel v1.1.0), $(rel v1.0.0)]" FAKE_CHANGED=schemas/tenant-manifest.schema.json \
  expect "newer, the schema changed: fails naming it" 1 "changes schemas/tenant-manifest.schema.json since v1.0.0"
FAKE_RELEASES="[$(rel v1.1.0), $(rel v1.0.0)]" FAKE_CHANGED="scripts/tenant_model.py roles/stack/templates/compose.yml.j2" \
  expect "newer, the model and compose changed: fails naming both" 1 "scripts/tenant_model.py roles/stack/templates/compose.yml.j2"
FAKE_RELEASES="[$(rel v2.0.0 true), $(rel v1.5.0 false true), $(rel v1.0.0)]" FAKE_CHANGED=scripts/tenant_model.py \
  expect "drafts and pre-releases are not releases" 0 "its newest release"
FAKE_RELEASES="[$(rel v0.9.0)]" expect "SOURCE newer than every release" 1 "newer than"
FAKE_RELEASES="[]" expect "no release at all" 1 "no published release"
FAKE_GH_FAIL=1 expect "GitHub cannot answer" 1 "HTTP 500"
source_at main
expect "SOURCE names no release" 1 "records no release"

if [ "$failures" -gt 0 ]; then
  echo "$failures platform-drift.sh case(s) failed"
  exit 1
fi
