#!/usr/bin/env bash
# shellcheck disable=SC2016 # check's second argument is evaluated when it runs, so it is single-quoted on purpose.
# ci-apt-ubuntu-only.sh's decisions, on a throwaway sources.list.d: on a GitHub-hosted Linux runner it sets aside every
# source that names no Ubuntu archive and keeps Ubuntu's own; anywhere else it changes nothing.
set -euo pipefail

SCRIPT="$(cd "$(dirname "$0")" && pwd)/ci-apt-ubuntu-only.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
fail=0
check() { if eval "$2"; then echo "PASS $1"; else echo "FAIL $1" >&2; fail=1; fi; }

fixture() {
  rm -rf "$work/d" && mkdir "$work/d"
  printf 'Types: deb\nURIs: mirror+file:/etc/apt/apt-mirrors.txt\nSuites: noble noble-updates\nComponents: main universe\n' \
    >"$work/d/ubuntu.sources"
  printf 'deb http://security.ubuntu.com/ubuntu noble-security main\n' >"$work/d/security.list"
  printf 'deb [arch=amd64] https://packages.microsoft.com/ubuntu/24.04/prod noble main\n' >"$work/d/microsoft-prod.list"
  printf 'Types: deb\nURIs: https://packages.microsoft.com/repos/azure-cli/\nSuites: noble\n' >"$work/d/azure-cli.sources"
}

fixture
GITHUB_ACTIONS=true RUNNER_OS=Linux SUDO='' APT_SOURCES_DIR="$work/d" "$SCRIPT" >"$work/out"
check "keeps the runner's Ubuntu mirror source" '[ -f "$work/d/ubuntu.sources" ]'
check "keeps an Ubuntu security source" '[ -f "$work/d/security.list" ]'
check "sets aside packages.microsoft.com (.list)" \
  '[ ! -e "$work/d/microsoft-prod.list" ] && [ -f "$work/d/microsoft-prod.list.disabled-by-kit-ci" ]'
check "sets aside a third-party deb822 source" \
  '[ ! -e "$work/d/azure-cli.sources" ] && [ -f "$work/d/azure-cli.sources.disabled-by-kit-ci" ]'
check "names each source it sets aside" '[ "$(grep -c "set aside" "$work/out")" -eq 2 ]'

GITHUB_ACTIONS=true RUNNER_OS=Linux SUDO='' APT_SOURCES_DIR="$work/d" "$SCRIPT" >"$work/out"
check "a second run changes nothing" '[ ! -s "$work/out" ] && [ "$(ls "$work/d" | wc -l)" -eq 4 ]'

for vars in "RUNNER_OS=Linux" "GITHUB_ACTIONS=true RUNNER_OS=macOS" "GITHUB_ACTIONS=false RUNNER_OS=Linux"; do
  fixture
  read -r -a assign <<<"$vars"
  env -u GITHUB_ACTIONS -u RUNNER_OS "${assign[@]}" SUDO='' APT_SOURCES_DIR="$work/d" "$SCRIPT"
  check "outside a GitHub-hosted Linux runner ($vars) it changes nothing" \
    '[ -f "$work/d/microsoft-prod.list" ] && [ -f "$work/d/azure-cli.sources" ]'
done

GITHUB_ACTIONS=true RUNNER_OS=Linux SUDO='' APT_SOURCES_DIR="$work/missing" "$SCRIPT"
check "a missing sources.list.d is not an error" 'true'

exit "$fail"
