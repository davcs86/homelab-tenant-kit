#!/usr/bin/env bash
# Exercises ci-verdict.sh's decisions against a fake gh: which runs it believes, and that any doubt means "not passed";
# the gate's decisions; and which changes count as docs/ only, on a git repository made here.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/ci-verdict.sh"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT
mkdir -p "$WORK/bin"
export CALLS="$WORK/calls" GITHUB_REPOSITORY=example/kit CI_VERDICT_WAIT=0
tree=1111111111111111111111111111111111111111
export GITHUB_SHA=3333333333333333333333333333333333333333
head=4444444444444444444444444444444444444444

# FAKE_RUNS: the run ids the artifact query's filter leaves; FAKE_RUN_<id>: what the run query's filter prints for it
# ("<head sha> <url>"); FAKE_HEADS: the heads the merged-pull-request query's filter leaves, from its
# FAKE_HEADS_FROM'th call on; FAKE_GREEN_PUSH: what the push-run query's filter prints.
cat >"$WORK/bin/gh" <<'FAKE'
#!/usr/bin/env bash
echo "gh $*" >>"$CALLS"
# As gh does on an error with --jq: GitHub's answer on stdout, unfiltered.
fail() { echo "{\"message\":\"an error\",\"status\":\"$1\"}"; echo "gh: HTTP $1" >&2; exit 1; }
case "$2" in
  */actions/artifacts\?*)
    [ -z "${FAKE_LIST_FAILS:-}" ] || fail 500
    for id in ${FAKE_RUNS:-}; do echo "$id"; done ;;
  */actions/workflows/ci.yml/runs\?*)
    [ -z "${FAKE_PUSH_FAILS:-}" ] || fail 500
    [ -z "${FAKE_GREEN_PUSH:-}" ] || echo "$FAKE_GREEN_PUSH" ;;
  */actions/runs/*)
    id="${2##*/}"
    [ "$id" != "${FAKE_RUN_FAILS:-}" ] || fail 404
    run="FAKE_RUN_$id"
    [ -z "${!run:-}" ] || echo "${!run}" ;;
  */commits/*/pulls)
    [ -z "${FAKE_PULLS_FAIL:-}" ] || fail 500
    [ "$(grep -c '/pulls ' "$CALLS")" -lt "${FAKE_HEADS_FROM:-1}" ] || for h in ${FAKE_HEADS:-}; do echo "$h"; done ;;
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
[ "$(wc -l <"$CALLS")" -eq 1 ] || { echo "FAIL find asks for a pull request with no artifact to believe" >&2; exit 1; }
echo "PASS find: no artifact, the pull request is not asked for"
export FAKE_HEADS="$head"
FAKE_RUNS=7 FAKE_RUN_7="$head https://example/runs/7" expect "find: a green run of the merged pull request's head passed it" 0 https://example/runs/7 find "$tree"
grep -qF "repos/example/kit/actions/artifacts?name=ci-green-$tree&per_page=100" "$CALLS" || { echo "FAIL find did not ask for the artifact by name" >&2; exit 1; }
echo "PASS find: asks for the artifact by its name"
grep -q 'select((.expired | not) and .workflow_run.repository_id == .workflow_run.head_repository_id)' "$CALLS" ||
  { echo "FAIL find does not leave out expired artifacts and forks' runs" >&2; exit 1; }
echo "PASS find: leaves out an expired artifact and a fork's run"
grep -q 'select(.path == ".github/workflows/ci.yml" and .repository.id == .head_repository.id and .event == "pull_request" and .conclusion == "success")' "$CALLS" ||
  { echo "FAIL find does not require a green pull request run of ci.yml" >&2; exit 1; }
echo "PASS find: requires the run to be ci.yml's, of this repository, a pull request's and green"
grep -qF "repos/example/kit/commits/$GITHUB_SHA/pulls --jq .[] | select(.merged_at != null and .merge_commit_sha == \"$GITHUB_SHA\" and .head.repo.full_name == \"example/kit\") | .head.sha" "$CALLS" ||
  { echo "FAIL find does not ask for the pull request merged into GITHUB_SHA" >&2; exit 1; }
echo "PASS find: asks for the pull request merged as GITHUB_SHA, of this repository"
FAKE_RUNS=7 expect "find: a failed run's artifact, or another workflow's, is not believed" 0 "" find "$tree"
FAKE_RUNS=7 FAKE_RUN_7="5555555555555555555555555555555555555555 https://example/runs/7" \
  expect "find: a green run of another branch for the same tree is not believed" 0 "" find "$tree"
FAKE_RUNS=7 FAKE_RUN_7="$head https://example/runs/7" FAKE_HEADS="" expect "find: the commit has no merged pull request, not believed" 0 "" find "$tree"
grep -q "no pull request is listed as merged into $GITHUB_SHA" "$WORK/err" || { echo "FAIL find does not say no pull request was listed" >&2; exit 1; }
[ "$(grep -c '/pulls ' "$CALLS")" -eq 3 ] || { echo "FAIL find does not ask three times for the pull request" >&2; exit 1; }
echo "PASS find: asks three times for the pull request, then says none is listed"
FAKE_RUNS=7 FAKE_RUN_7="$head https://example/runs/7" FAKE_HEADS_FROM=2 expect "find: the pull request is listed on the second attempt, believed" 0 https://example/runs/7 find "$tree"
FAKE_RUNS=7 FAKE_RUN_7="$head https://example/runs/7" FAKE_PULLS_FAIL=1 expect "find: GitHub cannot list the pull requests, not believed" 0 "" find "$tree"
FAKE_RUNS=7 FAKE_RUN_7="$head https://example/runs/7" GITHUB_SHA="" expect "find: no commit to ask about, not believed" 0 "" find "$tree"
FAKE_RUNS="7 8" FAKE_RUN_8="$head https://example/runs/8" expect "find: the next run is asked when the first is not believed" 0 https://example/runs/8 find "$tree"
FAKE_RUNS="7 8" FAKE_RUN_FAILS=7 FAKE_RUN_8="$head https://example/runs/8" expect "find: a run GitHub cannot show is passed over" 0 https://example/runs/8 find "$tree"
FAKE_RUNS=7 FAKE_RUN_7="$head https://example/runs/7" FAKE_LIST_FAILS=1 expect "find: GitHub cannot list the artifacts, nothing printed and no failure" 0 "" find "$tree"
grep -q "taking the tree as not passed" "$WORK/err" || { echo "FAIL find does not say why it found nothing" >&2; exit 1; }
echo "PASS find: says it takes the tree as not passed"

expect "green-push: no green run of the commit's push" 0 "" green-push "$head"
FAKE_GREEN_PUSH=https://example/runs/9 expect "green-push: the commit's push to main ran green" 0 https://example/runs/9 green-push "$head"
grep -qF "repos/example/kit/actions/workflows/ci.yml/runs?head_sha=$head&branch=main&event=push&status=success" "$CALLS" ||
  { echo "FAIL green-push does not ask for a green ci.yml run of the commit's push to main" >&2; exit 1; }
echo "PASS green-push: asks for a green ci.yml run of the commit's push to main"
FAKE_GREEN_PUSH=https://example/runs/9 FAKE_PUSH_FAILS=1 expect "green-push: GitHub cannot list the runs, nothing printed and no failure" 0 "" green-push "$head"
expect "green-push: a branch name is refused" 2 "" green-push main

# docs-only compares a commit with HEAD in the directory it runs in: a repository with one commit per kind of change.
repo="$WORK/repo"
git init -q -b main "$repo"
commit() { git -C "$repo" add -A && git -C "$repo" -c user.name=t -c user.email=t@example.invalid commit -q --allow-empty -m "$1" && git -C "$repo" rev-parse HEAD; }
mkdir -p "$repo/docs/specs" "$repo/go"
echo a >"$repo/docs/specs/a.md" && echo b >"$repo/go/b.go" && echo c >"$repo/README.md"
base="$(commit base)"
docs_only() { # <case> <exit>
  local code=0
  (cd "$repo" && "$BASH" "$SCRIPT" docs-only "$base" 2>"$WORK/err") || code=$?
  [ "$code" -eq "$2" ] || { echo "FAIL docs-only: $1: exit $code, want $2" >&2; cat "$WORK/err" >&2; exit 1; }
  echo "PASS docs-only: $1"
}
docs_only "nothing changed is not a docs change" 1
echo a2 >"$repo/docs/specs/a.md" && echo n >"$repo/docs/new.md" && commit docs >/dev/null
docs_only "files under docs/ changed and were added" 0
echo c2 >"$repo/README.md" && commit readme >/dev/null
docs_only "README.md changed with them (a Go test reads it)" 1
git -C "$repo" reset -q --hard "$base" && git -C "$repo" rm -q docs/specs/a.md && commit removed >/dev/null
docs_only "a file under docs/ removed" 0
git -C "$repo" reset -q --hard "$base" && echo b2 >"$repo/go/b.go" && commit code >/dev/null
docs_only "code changed" 1
git -C "$repo" reset -q --hard "$base" && echo a2 >"$repo/docs/specs/a.md" && echo b2 >"$repo/go/b.go" && commit mixed >/dev/null
docs_only "docs and code changed" 1
git -C "$repo" reset -q --hard "$base" && git -C "$repo" mv go/b.go docs/b.go && commit moved >/dev/null
docs_only "a file moved from code into docs/" 1
git -C "$repo" reset -q --hard "$base" && mkdir "$repo/docs2" && echo x >"$repo/docs2/x.md" && commit lookalike >/dev/null
docs_only "a directory whose name only starts with docs" 1
base=2222222222222222222222222222222222222222
docs_only "a commit git cannot find" 1
grep -q "taking the change as not only docs/" "$WORK/err" || { echo "FAIL docs-only does not say why it ran everything" >&2; exit 1; }
echo "PASS docs-only: says it takes the change as not only docs/"
git init -q --bare -b main "$WORK/origin.git" && git -C "$repo" remote add origin "$WORK/origin.git" && git -C "$repo" push -q origin main
git clone -q --depth=1 "file://$WORK/origin.git" "$WORK/shallow"
echo a3 >"$repo/docs/specs/a.md" && commit docs-again >/dev/null && git -C "$repo" push -q origin main
git -C "$WORK/shallow" fetch -q --depth=1 origin main && git -C "$WORK/shallow" reset -q --hard FETCH_HEAD
base="$(git -C "$repo" rev-parse HEAD^)" repo="$WORK/shallow"
docs_only "a base the shallow checkout lacks is fetched" 0

expect "gate: every job passed" 0 "" gate true success success success
expect "gate: a job failed" 1 "" gate true success failure success
expect "gate: a job was skipped in a run that ran" 1 "" gate true success skipped success
expect "gate: the run was cancelled" 1 "" gate true success cancelled cancelled
expect "gate: the tree had passed, nothing else ran" 0 "" gate false success skipped skipped
expect "gate: the tree had passed, yet a job failed" 1 "" gate false success failure skipped
expect "gate: verdict failed, so run is empty" 1 "" gate "" failure skipped skipped
expect "gate: nothing succeeded" 1 "" gate false skipped skipped
expect "gate: no result given" 2 "" gate true

verdict="$(awk '/^  verdict:$/{f=1} /^  contracts:$/{f=0} f' "$(dirname "$SCRIPT")/../.github/workflows/ci.yml")"
grep -qxF '          fetch-depth: 2' <<<"$verdict" || { echo "FAIL ci.yml: verdict's checkout lacks the merge commit's first parent" >&2; exit 1; }
[ "$(grep -cF 'scripts/ci-verdict.sh docs-only' <<<"$verdict")" -eq 2 ] || { echo "FAIL ci.yml: verdict does not ask docs-only for a pull request and a push" >&2; exit 1; }
# shellcheck disable=SC2016  # the workflow's own text, not expanded here
grep -qF 'scripts/ci-verdict.sh green-push "$BEFORE"' <<<"$verdict" || { echo "FAIL ci.yml: a docs-only push skips without a green previous commit" >&2; exit 1; }
# shellcheck disable=SC2016  # the workflow's own text, not expanded here
[ "$(grep -cF '[[ "$passed" == https://* ]]' <<<"$verdict")" -eq 2 ] || { echo "FAIL ci.yml: verdict believes an answer that is not a run's URL" >&2; exit 1; }
echo "PASS ci.yml: verdict has both parents, asks docs-only for both events and a push for its green previous commit"

green="$(awk '/^  green:$/{f=1} f' "$(dirname "$SCRIPT")/../.github/workflows/ci.yml")"
grep -qxF '    name: CI Gate' <<<"$green" || { echo "FAIL ci.yml: green is not the check named CI Gate" >&2; exit 1; }
grep -qxF '    if: always()' <<<"$green" || { echo "FAIL ci.yml: green does not run always()" >&2; exit 1; }
# shellcheck disable=SC2016  # the workflow's own text, not expanded here
grep -qF 'scripts/ci-verdict.sh gate "$RUN" $RESULTS' <<<"$green" || { echo "FAIL ci.yml: green does not call the gate" >&2; exit 1; }
[ "$(grep -cxF "        if: needs.verdict.outputs.run == 'true'" <<<"$green")" -eq 2 ] ||
  { echo "FAIL ci.yml: green records a tree on a run that ran nothing" >&2; exit 1; }
echo "PASS ci.yml: green is CI Gate, runs always, calls the gate, records only a run that ran"
