#!/usr/bin/env bash
# Fails while the newest platform release changes a file edgerules.go mirrors (or the schema) from the release
# go/scaffold/edgeschema/SOURCE records. Reads only; needs gh authenticated (GH_TOKEN).
set -euo pipefail
shopt -s inherit_errexit

platform="${PLATFORM_REPOSITORY:-davcs86/homelab-platform}"
root="$(cd "$(dirname "$0")/.." && pwd)"
mirrored=(schemas/tenant-manifest.schema.json scripts/tenant_model.py roles/stack/templates/compose.yml.j2)

note() {
  echo "$1"
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then echo "- $1" >>"$GITHUB_STEP_SUMMARY"; fi
}

fail() {
  echo "::error::platform-drift: $1" >&2
  exit 1
}

pinned="$(sed -n 's/.* at release \(v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\) .*/\1/p' "$root/go/scaffold/edgeschema/SOURCE")"
[ -n "$pinned" ] || fail "go/scaffold/edgeschema/SOURCE records no release vX.Y.Z"

newest="$(gh api "repos/${platform}/releases?per_page=100" --jq '[.[] | select((.draft | not) and (.prerelease | not))
  | .tag_name | select(test("^v[0-9]+\\.[0-9]+\\.[0-9]+$"))] | sort_by(ltrimstr("v") | split(".") | map(tonumber)) | last // ""')"
[ -n "$newest" ] || fail "${platform} has no published release vX.Y.Z"
if [ "$newest" = "$pinned" ]; then
  note "The kit mirrors ${platform} ${pinned}, its newest release."
  exit 0
fi
[ "$(printf '%s\n%s\n' "$pinned" "$newest" | sort -V | tail -n 1)" = "$newest" ] ||
  fail "SOURCE records ${pinned}, newer than ${platform}'s newest release ${newest}"

changed=()
for f in "${mirrored[@]}"; do
  old="$(gh api "repos/${platform}/contents/${f}?ref=${pinned}" --jq .sha)"
  new="$(gh api "repos/${platform}/contents/${f}?ref=${newest}" --jq .sha)"
  [ "$old" = "$new" ] || changed+=("$f")
done
if [ "${#changed[@]}" -eq 0 ]; then
  note "${platform} ${newest} changes nothing the kit mirrors from ${pinned}: move SOURCE and edgeRulesRelease with the next change."
  exit 0
fi
fail "${platform} ${newest} changes ${changed[*]} since ${pinned}: re-read them, update go/scaffold/edgerules.go and the vendored schema, then SOURCE and edgeRulesRelease"
