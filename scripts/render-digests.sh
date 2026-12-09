#!/usr/bin/env bash
# Renders each tenantkit.yaml with the kit at <git-ref> and writes <out-dir>/<config>.digests (see renderdigests).
# A configuration that uses a key newer than <git-ref> must be passed without that key.
set -euo pipefail
[ $# -ge 3 ] || { echo "usage: $0 <git-ref> <out-dir> <tenantkit.yaml>..." >&2; exit 2; }
ref=$1 out=$(realpath "$2"); shift 2
root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
configs=(); for c in "$@"; do configs+=("$(realpath "$c")"); done
wt=$(mktemp -d)
trap 'git -C "$root" worktree remove --force "$wt" >/dev/null 2>&1 || true; rm -rf "$wt"' EXIT
git -C "$root" worktree add --detach "$wt" "$ref" >/dev/null 2>&1
mkdir -p "$wt/go/cmd/renderdigests"
cp "$root/scripts/renderdigests/main.go" "$wt/go/cmd/renderdigests/"
go -C "$wt/go" run ./cmd/renderdigests "$out" "${configs[@]}"
