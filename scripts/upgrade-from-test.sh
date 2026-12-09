#!/usr/bin/env bash
# Spec 2026-12-09 9.2: a tenant the kit at <git-ref> generates (from a <config> it accepts) upgrades with this checkout's
# kit, keeps its tenant-owned files but v1.1's four adds, and stays green. Needs git, docker and the scaffold tests' PATH.
set -euo pipefail
[ $# -eq 2 ] || { echo "usage: $0 <git-ref> <tenantkit.yaml>" >&2; exit 2; }
ref=$1 config=$(realpath "$2")
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
work=$(mktemp -d "${TMPDIR:-/tmp}/tenantkit-upgrade-from-XXXXXX")
wt=$work/kit tenant=$work/tenant image="tenantkit-upgrade-from:${work##*-}"
digests=$work/$(basename "${config%.*}").digests
cleanup() {
  git -C "$root" worktree remove --force "$wt" >/dev/null 2>&1 || true
  docker rmi -f "$image" >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
export TENANTKIT_CODEGEN=local PATH="$work/bin:$PATH"
# The tenant-owned files kit v1.1 adds, each written only when absent.
added=(api/internal/legacy/import.go api/internal/listeners/listeners.go api/internal/tasks/tasks.go scripts/smoke-contract.sh)

# tenantOwned <kit go dir>: the paths that kit renders as tenant-owned for the configuration, and tenantkit.yaml.
tenantOwned() {
  go -C "$1" run "$root/scripts/renderdigests/main.go" "$work" "$config"
  { awk '$2 == "tenant" {print $3}' "$digests"; echo tenantkit.yaml; } | sort
}

echo "== tenantkit new with the kit at $ref"
git -C "$root" worktree add --detach "$wt" "$ref" >/dev/null
go -C "$wt/go" build -o "$work/bin/protoc-gen-tenantkit" ./cmd/protoc-gen-tenantkit
go -C "$wt/go" run ./cmd/tenantkit new --config "$config" --kit-path "$wt/go" "$tenant"
tenantOwned "$wt/go" >"$work/before.list"
mapfile -t before <"$work/before.list"
(cd "$tenant" && sha256sum -- "${before[@]}") >"$work/before.sha256"

echo "== go tool tenantkit upgrade with this checkout's kit"
go -C "$root/go" build -o "$work/bin/protoc-gen-tenantkit" ./cmd/protoc-gen-tenantkit
kit=$(go -C "$root/go" list -m)
(cd "$tenant" && go mod edit -replace="$kit=$root/go" && go tool tenantkit upgrade)

echo "== tenant-owned files"
(cd "$tenant" && sha256sum --quiet -c "$work/before.sha256") || { echo "upgrade changed tenant-owned files" >&2; exit 1; }
new=$(comm -13 "$work/before.list" <(tenantOwned "$root/go"))
if [ "$new" != "$(printf '%s\n' "${added[@]}")" ]; then
  printf 'upgrade added tenant-owned files:\n%s\nwant:\n%s\n' "$new" "$(printf '%s\n' "${added[@]}")" >&2
  exit 1
fi
for f in "${added[@]}"; do [ -f "$tenant/$f" ] || { echo "upgrade did not write $f" >&2; exit 1; }; done
echo "unchanged: ${#before[@]} tenant-owned files; added: ${added[*]}"

echo "== the upgraded tenant"
cd "$tenant"
go tool tenantkit check
go test -race ./...
go mod vendor
docker build -q -f api/Dockerfile -t "$image" . >/dev/null
scripts/smoke.sh "$image"
echo "upgrade from $ref: green"
