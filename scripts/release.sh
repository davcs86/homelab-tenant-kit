#!/usr/bin/env bash
# One step of a kit release, resumable on its commit: an artefact this version already has is skipped when it is this
# commit's and refused, with nothing written, when it is another's. Needs GITHUB_SHA and GITHUB_REPOSITORY. The commit
# is RELEASE_SHA when set, a commit of main that verify checks, else GITHUB_SHA; image and npm take its files from
# the directory they run in, which the caller checks out at that commit.
set -euo pipefail
shopt -s inherit_errexit

usage() {
  echo "usage: release.sh verify <version> | tag <tag> | image <image> | npm <package-dir> <version> | release <version>" >&2
  exit 2
}

head="${GITHUB_SHA:?GITHUB_SHA is unset}"
sha="${RELEASE_SHA:-$head}"
here="$(cd "$(dirname "$0")" && pwd)"
repo="${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is unset}"

note() {
  echo "$1"
  if [ -n "${GITHUB_STEP_SUMMARY:-}" ]; then echo "- $1" >>"$GITHUB_STEP_SUMMARY"; fi
}

fail() {
  echo "::error::release: $1" >&2
  exit 1
}

# tag_state prints absent or here, and fails when the tag names another commit.
tag_state() {
  local at
  at="$(gh api "repos/${repo}/git/matching-refs/tags/$1" --jq "map(select(.ref == \"refs/tags/$1\")) | .[0].object.sha // \"\"")"
  case "$at" in
    "") echo absent ;;
    "$sha") echo here ;;
    *) fail "tag $1 exists at $at, not $sha" ;;
  esac
}

# image_state prints absent or here, and fails when the tag holds another revision or the registry cannot answer.
image_state() {
  local out rev
  if out="$(docker pull --quiet "$1" 2>&1)"; then
    rev="$(docker inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$1")"
    if [ "$rev" = "$sha" ]; then
      echo here
      return
    fi
    fail "$1 exists with revision ${rev:-none}, not $sha; a pushed tag is never overwritten"
  fi
  if grep -qiE 'manifest unknown|not found' <<<"$out"; then
    echo absent
    return
  fi
  fail "cannot tell whether $1 exists: $out"
}

# npm_state prints absent or here for <name>@<version>, and fails when another commit published it.
npm_state() {
  local out head
  if ! out="$(npm view "$1@$2" version gitHead --json 2>&1)"; then
    if grep -q E404 <<<"$out"; then
      echo absent
      return
    fi
    fail "cannot tell whether $1@$2 is published: $out"
  fi
  if [ -z "$out" ]; then
    echo absent
    return
  fi
  head="$(node -e 'let s = ""; process.stdin.on("data", (d) => (s += d)).on("end", () => console.log(JSON.parse(s).gitHead ?? ""))' <<<"$out")"
  if [ "$head" = "$sha" ]; then
    echo here
    return
  fi
  fail "$1@$2 is published from ${head:-an unrecorded commit}, not $sha"
}

case "${1:-}" in
  verify)
    [ $# -eq 2 ] || usage
    version="$2"
    [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || fail "version $version is not vX.Y.Z or vX.Y.Z-<suffix>"
    [ "${GITHUB_REF:-}" = refs/heads/main ] || fail "a release runs on main, not ${GITHUB_REF:-an unknown ref}"
    [[ "$sha" =~ ^[0-9a-f]{40}([0-9a-f]{24})?$ ]] || fail "the commit to release, $sha, is not a full commit SHA"
    if [ "$sha" != "$head" ]; then
      # compare/<base>...<head> says where head stands: ahead of a commit that is in its history.
      if ! ahead="$(gh api "repos/${repo}/compare/${sha}...${head}" --jq .status)"; then ahead=unknown; fi
      [ "$ahead" = ahead ] || fail "$sha is not a commit of main behind its head: $head is ${ahead:-unknown} against it"
      note "releasing $sha, a commit of main behind its head $head"
    fi
    # ci.yml runs on the push; cross-product.yml only when dispatched on main, for a commit about to be released.
    for workflow in ci:push cross-product:workflow_dispatch; do
      event="${workflow#*:}"
      workflow="${workflow%%:*}"
      green="$(gh api "repos/${repo}/actions/workflows/${workflow}.yml/runs?head_sha=${sha}&branch=main&event=${event}&status=success" --jq .total_count)"
      if [ "$green" = 0 ] && [ "$workflow" = cross-product ]; then
        fail "no successful cross-product run on main for $sha: dispatch cross-product.yml on main and wait for it"
      fi
      [ "$green" != 0 ] || fail "no successful $workflow run on main for $sha"
    done
    for tag in "$version" "go/$version"; do
      state="$(tag_state "$tag")"
      note "tag $tag: $state"
    done
    ;;
  tag)
    [ $# -eq 2 ] || usage
    state="$(tag_state "$2")"
    if [ "$state" = absent ]; then
      gh api "repos/${repo}/git/refs" -f "ref=refs/tags/$2" -f "sha=$sha" --silent
      note "tag $2: created at $sha"
    else
      note "tag $2: already at $sha, skipped"
    fi
    ;;
  image)
    [ $# -eq 2 ] || usage
    state="$(image_state "$2")"
    if [ "$state" = absent ]; then
      [ "$(git rev-parse HEAD)" = "$sha" ] || fail "the image would be built from $(git rev-parse HEAD), not $sha"
      "$here/docker-pull.sh" -f codegen/Dockerfile
      "$here/retry-on-go-network.sh" -- docker build -f codegen/Dockerfile --label "org.opencontainers.image.revision=${sha}" -t "$2" .
    fi
    # A pushed tag is never overwritten, so the image lints this commit's proto before it is pushed.
    docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/workspace" "$2" lint || fail "$2 fails lint on this commit; this step pushed nothing"
    if [ "$state" = absent ]; then
      # ghcr.io can answer 404 for a layer it has just accepted; the client ends in "unknown blob". Layers already
      # accepted stay, so a repeated push goes further. Any other failure is not retried.
      attempt=1
      push_log="$(mktemp)"
      until docker push "$2" 2>&1 | tee "$push_log"; do
        if ! grep -q 'unknown blob' "$push_log" || [ "$attempt" -ge 5 ]; then fail "docker push $2 failed on attempt $attempt"; fi
        note "codegen image: push attempt $attempt ended in unknown blob, retrying"
        attempt=$((attempt + 1))
        sleep "${RELEASE_PUSH_PAUSE:-15}"
      done
      note "codegen image: lint passed, pushed $(docker inspect --format '{{index .RepoDigests 0}}' "$2")"
    else
      note "codegen image: $(docker inspect --format '{{index .RepoDigests 0}}' "$2") already holds $sha and passes lint, skipped"
    fi
    ;;
  npm)
    [ $# -eq 3 ] || usage
    name="$(node -p 'require(process.argv[1]).name' "$(cd "$2" && pwd)/package.json")"
    state="$(npm_state "$name" "${3#v}")"
    if [ "$state" = absent ]; then
      dist=latest
      if [[ "$3" == *-* ]]; then dist=next; fi
      (cd "$2" && npm publish --tag "$dist")
      note "npm ${name}@${3#v}: published under $dist"
    else
      note "npm ${name}@${3#v}: already published from $sha, skipped"
    fi
    ;;
  release)
    [ $# -eq 2 ] || usage
    [ "$(tag_state "$2")" = here ] || fail "tag $2 is not at $sha: the release follows the tags"
    # On an error gh prints GitHub's answer on stdout: only a 404 means there is none.
    if out="$(gh api "repos/${repo}/releases/tags/$2" --jq .html_url 2>&1)"; then
      note "release $2: $out exists, skipped"
    elif grep -q 'HTTP 404' <<<"$out"; then
      prerelease=false
      if [[ "$2" == *-* ]]; then prerelease=true; fi
      url="$(gh api "repos/${repo}/releases" -f "tag_name=$2" -F generate_release_notes=true -F "prerelease=${prerelease}" --jq .html_url)"
      note "release $2: created $url"
    else
      fail "cannot tell whether release $2 exists: $out"
    fi
    ;;
  *) usage ;;
esac
