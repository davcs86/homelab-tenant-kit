#!/usr/bin/env bash
# Spec 2026-12-09 9.2: a tenant the kit at <git-ref> generates (from a <config> it accepts) upgrades with this checkout's
# kit, keeps its tenant-owned files but the adds <git-ref> expects, and stays green; with a UI part, a copy outside git
# also passes generated-ui-smoke.sh. Needs git, docker and the scaffold tests' PATH, and Node and pnpm for a UI.
# --expect-only <git-ref> [ui] prints the tenant-owned files an upgrade from <git-ref> must add (with ui, to a tenant with
# the ui part), or "(none)", and runs nothing.
set -euo pipefail
usage="usage: $0 <git-ref> <tenantkit.yaml> | $0 --expect-only <git-ref> [ui]"

# expected_adds <git-ref> [ui]: the tenant-owned files this kit adds to a tenant <git-ref> generated, each written only
# when absent: every release before v1.4.0 gains v1.4.0's pre-change hook and, with ui, v1.4.0's UI slots, which only
# a tenant with the ui part has; every release before v1.4.2 gains v1.4.2's user-created hook and tenant workflow
# (.github/workflows/tenant.yml); v1.5.0 added none (its files are written only when a tenant is generated with
# ui.offline, never by an upgrade); every release before v1.7.0 gains, with ui, v1.7.0's error pages. A ref missing from
# the table is refused, so a new release cannot be tested against a guess. They are printed sorted, as the comparison
# below lists them.
expected_adds() {
  {
    case "$1" in
      v1.0.0) printf '%s\n' api/internal/hooks/roleloss.go api/internal/legacy/import.go api/internal/listeners/listeners.go \
        api/internal/tasks/tasks.go scripts/smoke-contract.sh ;;
      v1.1.0 | v1.2.0) printf '%s\n' api/internal/hooks/roleloss.go ;;
      v1.3.5 | v1.4.0 | v1.4.1 | v1.4.2 | v1.5.0 | v1.5.4 | v1.6.0 | v1.7.0 | v1.8.0) ;;
      *) echo "upgrade-from-test.sh: no expected adds for $1; add the ref to expected_adds" >&2; return 2 ;;
    esac
    case "$1" in
      v1.7.0 | v1.8.0) ;;
      *) [ "${2:-}" != ui ] || printf '%s\n' ui/src/error.html ui/src/routes/+error.svelte ;;
    esac
    case "$1" in
      v1.4.2 | v1.5.0 | v1.5.4 | v1.6.0 | v1.7.0 | v1.8.0) return 0 ;;
      v1.4.*) ;;
      *)
        printf '%s\n' api/internal/hooks/prechange.go
        [ "${2:-}" != ui ] || printf '%s\n' ui/src/lib/slots/Layout.svelte ui/src/lib/slots/account.ts ui/src/lib/slots/handle.ts
        ;;
    esac
    printf '%s\n' api/internal/hooks/usercreated.go .github/workflows/tenant.yml
  } | sort
  return "${PIPESTATUS[0]}"
}

if [ "${1:-}" = --expect-only ]; then
  [ $# -eq 2 ] || { [ $# -eq 3 ] && [ "$3" = ui ]; } || { echo "$usage" >&2; exit 2; }
  adds=$(expected_adds "$2" "${3:-}") || exit 2
  echo "${adds:-(none)}"
  exit 0
fi
[ $# -eq 2 ] || { echo "$usage" >&2; exit 2; }
ref=$1 config=$(realpath "$2")
ui=""
! grep -Eq '^parts: *\[.*\bui\b' "$config" || ui=ui
adds=$(expected_adds "$ref" "$ui") || exit 2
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

# tenantOwned <kit go dir>: the paths that kit renders as tenant-owned for the configuration, and tenantkit.yaml.
tenantOwned() {
  go -C "$1" run "$root/scripts/renderdigests/main.go" "$work" "$config"
  { awk '$2 == "tenant" {print $3}' "$digests"; echo tenantkit.yaml; } | sort
}

echo "== tenantkit new with the kit at $ref"
git -C "$root" worktree add --detach "$wt" "$ref" >/dev/null
go -C "$wt/go" build -o "$work/bin/protoc-gen-tenantkit" ./cmd/protoc-gen-tenantkit
# Its last step is the new tenant's go mod tidy: a proxy or sum transport fault is retried on a fresh directory.
"$root/scripts/retry-on-go-network.sh" --clean "$tenant" -- \
  go -C "$wt/go" run ./cmd/tenantkit new --config "$config" --kit-path "$wt/go" "$tenant"
tenantOwned "$wt/go" >"$work/before.list"
mapfile -t before <"$work/before.list"
(cd "$tenant" && sha256sum -- "${before[@]}") >"$work/before.sha256"

echo "== go tool tenantkit upgrade with this checkout's kit"
go -C "$root/go" build -o "$work/bin/protoc-gen-tenantkit" ./cmd/protoc-gen-tenantkit
kit=$(go -C "$root/go" list -m)
# The replace stands for the documented go get <kit>@<version> and leaves the required version, which upgrade writes as
# kit:, alone. go mod tidy follows as documented: go refuses to run the tool once a kit dependency has moved.
(cd "$tenant" && go mod edit -replace="$kit=$root/go")
"$root/scripts/retry-on-go-network.sh" -- go -C "$tenant" mod tidy
(cd "$tenant" && go tool tenantkit upgrade)

echo "== tenant-owned files"
(cd "$tenant" && sha256sum --quiet -c "$work/before.sha256") || { echo "upgrade changed tenant-owned files" >&2; exit 1; }
new=$(comm -13 "$work/before.list" <(tenantOwned "$root/go"))
if [ "$new" != "$adds" ]; then
  printf 'upgrade added tenant-owned files:\n%s\nwant:\n%s\n' "${new:-(none)}" "${adds:-(none)}" >&2
  exit 1
fi
mapfile -t added < <(printf '%s' "$adds" | sed '/^$/d')
for f in "${added[@]}"; do [ -f "$tenant/$f" ] || { echo "upgrade did not write $f" >&2; exit 1; }; done
echo "unchanged: ${#before[@]} tenant-owned files; added: ${added[*]:-(none)}"

echo "== the upgraded tenant"
cd "$tenant"
go tool tenantkit check
go test -race ./...
go mod vendor
docker build -q -f api/Dockerfile -t "$image" . >/dev/null
scripts/smoke.sh "$image"

if [ -d ui ]; then
  echo "== the upgraded tenant's UI, on a copy outside git"
  ui=$work/ui-tenant
  mkdir "$ui"
  tar -C "$tenant" --exclude=./.git --exclude=./vendor -cf - . | tar -C "$ui" -xf -
  # Upgrade leaves the tenant-owned ui/package.json alone, so a tenant from before the acorn pin has none, and this copy,
  # which has no lockfile, would resolve acorn 8.19.1, which breaks the UI build; a real tenant's committed lockfile
  # predates it. The copy gets the pin the kit's template now carries, added to any overrides it has.
  node -e '
    const fs = require("node:fs"), f = process.argv[1], pkg = JSON.parse(fs.readFileSync(f, "utf8"));
    pkg.pnpm = { ...pkg.pnpm, overrides: { acorn: "8.19.0", ...(pkg.pnpm?.overrides ?? {}) } };
    fs.writeFileSync(f, JSON.stringify(pkg, null, "\t") + "\n");
  ' "$ui/ui/package.json"
  "$root/scripts/generated-ui-smoke.sh" "$ui"
fi
echo "upgrade from $ref: green"
