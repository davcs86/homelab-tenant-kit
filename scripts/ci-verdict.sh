#!/usr/bin/env bash
# Kit CI only: a commit's tree that passed ci.yml once is not run again (ci.yml's verdict and green jobs).
#   ci-verdict.sh name <tree>   prints the name of the artifact a run uploads once every job of it passed <tree>
#   ci-verdict.sh find <tree>   prints the URL of a run that passed <tree>, or nothing
# The tree (git rev-parse 'HEAD^{tree}') is every file of the commit, the workflows and these scripts included, so
# two commits with one tree are the same input to every job that reads nothing else: a pull request's merge commit
# and the commit main gets when it merges with main unmoved, most often. find believes an artifact only when it has
# not expired and its run is ci.yml's, in this repository and of a branch of it: a fork's run can upload any name.
# It prints nothing when in doubt, GitHub not answering included, and the caller then runs everything.
# Reads only; needs gh authenticated (GH_TOKEN, actions: read).
set -euo pipefail
shopt -s inherit_errexit

usage() {
  echo "usage: ci-verdict.sh name <tree> | find <tree>" >&2
  exit 2
}
[ $# -eq 2 ] && [[ "$2" =~ ^[0-9a-f]{40}([0-9a-f]{24})?$ ]] || usage
name="ci-green-$2"

case "$1" in
  name) echo "$name" ;;
  find)
    repo="${GITHUB_REPOSITORY:?}"
    if ! runs="$(gh api "repos/${repo}/actions/artifacts?name=${name}&per_page=100" \
      --jq '.artifacts[] | select((.expired | not) and .workflow_run.repository_id == .workflow_run.head_repository_id) | .workflow_run.id')"; then
      echo "ci-verdict.sh: cannot list the artifacts named $name; taking the tree as not passed" >&2
      exit 0
    fi
    for run in $runs; do
      url="$(gh api "repos/${repo}/actions/runs/${run}" \
        --jq 'select(.path == ".github/workflows/ci.yml" and .repository.id == .head_repository.id) | .html_url')" || continue
      if [ -n "$url" ]; then
        echo "$url"
        exit 0
      fi
    done
    ;;
  *) usage ;;
esac
