#!/usr/bin/env bash
# Exercises ci-verdict.sh's decisions against a fake gh: which runs it believes, and that any doubt means "not passed".
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/ci-verdict.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"
export CALLS="$WORK/calls" GITHUB_REPOSITORY=example/kit
tree=1111111111111111111111111111111111111111

# FAKE_RUNS: the run ids the artifact query's filter leaves; FAKE_URL_<id>: what the run query's filter prints for it.
cat >"$WORK/bin/gh" <<'FAKE'
#!/usr/bin/env bash
echo "gh $*" >>"$CALLS"
case "$2" in
  */actions/artifacts\?*)
    [ -z "${FAKE_LIST_FAILS:-}" ] || { echo "HTTP 500" >&2; exit 1; }
    for id in ${FAKE_RUNS:-}; do echo "$id"; done ;;
  */actions/runs/*)
    id="${2##*/}"
    [ "$id" != "${FAKE_RUN_FAILS:-}" ] || { echo "HTTP 404" >&2; exit 1; }
    url="FAKE_URL_$id"
    [ -z "${!url:-}" ] || echo "${!url}" ;;
esac
FAKE
chmod +x "$WORK/bin/gh"
export PATH="$WORK/bin:$PATH"

# expect <case> <exit> <output> <arguments...>
expect() {
  local name="$1" want="$2" out="$3" got code=0
  shift 3
  : >"$CALLS"
  got="$("$BASH" "$SCRIPT" "$@" 2>"$WORK/err")" || code=$?
  if [ "$code" -ne "$want" ] || [ "$got" != "$out" ]; then
    echo "FAIL $name: exit $code, printed \"$got\"; want exit $want and \"$out\"" >&2
    cat "$WORK/err" >&2
    exit 1
  fi
  echo "PASS $name"
}

expect "name: the artifact a passed tree is recorded under" 0 "ci-green-$tree" name "$tree"
expect "name: a SHA-256 tree" 0 "ci-green-$tree$(printf '2%.0s' {1..24})" name "$tree$(printf '2%.0s' {1..24})"
expect "a tree that is not an object id is refused" 2 "" find main
expect "a tree with a path in it is refused" 2 "" find "../$tree"
expect "no command is a usage error" 2 "" verdict "$tree"

expect "find: no artifact, nothing printed" 0 "" find "$tree"
FAKE_RUNS=7 FAKE_URL_7=https://example/runs/7 expect "find: a run of ci.yml in this repository passed it" 0 https://example/runs/7 find "$tree"
grep -qF "repos/example/kit/actions/artifacts?name=ci-green-$tree&per_page=100" "$CALLS" || { echo "FAIL find did not ask for the artifact by name" >&2; exit 1; }
echo "PASS find: asks for the artifact by its name"
grep -q 'select((.expired | not) and .workflow_run.repository_id == .workflow_run.head_repository_id)' "$CALLS" ||
  { echo "FAIL find does not leave out expired artifacts and forks' runs" >&2; exit 1; }
echo "PASS find: leaves out an expired artifact and a fork's run"
grep -q 'select(.path == ".github/workflows/ci.yml" and .repository.id == .head_repository.id)' "$CALLS" ||
  { echo "FAIL find does not require the run to be ci.yml's" >&2; exit 1; }
echo "PASS find: requires the run to be ci.yml's, of this repository"
FAKE_RUNS=7 expect "find: an artifact of another workflow's run is not believed" 0 "" find "$tree"
FAKE_RUNS="7 8" FAKE_URL_8=https://example/runs/8 expect "find: the next run is asked when the first is not believed" 0 https://example/runs/8 find "$tree"
FAKE_RUNS="7 8" FAKE_RUN_FAILS=7 FAKE_URL_8=https://example/runs/8 expect "find: a run GitHub cannot show is passed over" 0 https://example/runs/8 find "$tree"
FAKE_RUNS=7 FAKE_URL_7=https://example/runs/7 FAKE_LIST_FAILS=1 expect "find: GitHub cannot list the artifacts, nothing printed and no failure" 0 "" find "$tree"
grep -q "taking the tree as not passed" "$WORK/err" || { echo "FAIL find does not say why it found nothing" >&2; exit 1; }
echo "PASS find: says it takes the tree as not passed"
