#!/usr/bin/env bash
# Kit CI only: role-set-configs.sh <tenantkit.yaml>... prints, one a line and as given, the configurations whose
# generated UI runs its tests under every role set: for each distinct UI, the first one given that has it. ci.yml runs
# the others under the generated role set only (GENERATED_TENANTS_ROLE_SETS=generated), as a cross-product batch does
# for the indices `tenantkit cross-product role-sets` does not list. A role-set pass edits api/acl/roles.yaml and runs
# the same browser tests again, so two configurations are one UI to it when they render the same ui/ tree and role
# set (scaffold.CrossProductRoleSets' rule), carry the same overlay over those (testdata/overlays/<name>/, or
# GENERATED_TENANTS_OVERLAYS), and make the same ui choices in tenantkit.yaml, which the cross product never varies.
# A configuration without the ui part is never printed. Needs Go.
set -euo pipefail
shopt -s inherit_errexit

KIT="$(cd "$(dirname "$0")/.." && pwd)"
[ "$#" -gt 0 ] || { echo "usage: role-set-configs.sh <tenantkit.yaml>..." >&2; exit 2; }
for config in "$@"; do
  [ -f "$config" ] || { echo "role-set-configs.sh: no configuration $config" >&2; exit 2; }
done
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
OVERLAYS="${GENERATED_TENANTS_OVERLAYS:-$KIT/testdata/overlays}"
ROLES=api/acl/roles.yaml

mkdir "$WORK/digests"
paths=()
for config in "$@"; do paths+=("$(cd "$(dirname "$config")" && pwd)/$(basename "$config")"); done
go -C "$KIT/go" run "$KIT/scripts/renderdigests/main.go" "$WORK/digests" "${paths[@]}"

# ui_key <config>: empty without a rendered ui/ file.
ui_key() {
  local name digests overlay
  name="$(basename "$1" .yaml)"
  digests="$WORK/digests/$name.digests"
  overlay="$OVERLAYS/$name"
  grep -q '  ui/' "$digests" || return 0
  {
    grep -E "  (ui/.*|$ROLES)\$" "$digests" | sort
    if [ -d "$overlay" ]; then
      (cd "$overlay" && find . -type f \( -path './ui/*' -o -path "./$ROLES" \) -print0 | sort -z | xargs -0 -r sha256sum)
    fi
    grep -E '^ui:' "$1" || true
  } | sha256sum | cut -d' ' -f1
}

: >"$WORK/seen"
for config in "$@"; do
  key="$(ui_key "$config")"
  [ -n "$key" ] || continue
  if ! grep -qx -- "$key" "$WORK/seen"; then
    echo "$key" >>"$WORK/seen"
    echo "$config"
  fi
done
