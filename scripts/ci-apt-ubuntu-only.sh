#!/usr/bin/env bash
# Kit CI only: ci-apt-ubuntu-only.sh, run before a step whose apt-get update the job does not control (Playwright's
# `install --with-deps`), leaves apt only Ubuntu's own sources on a GitHub-hosted runner. The runner image ships
# third-party sources (packages.microsoft.com and others) that Chromium's system packages never come from, and one of
# them answering 403 or going unsigned makes apt-get update exit 100 and fails the job (2026-12-11, generate-batch).
# Each file under sources.list.d that names no Ubuntu archive or mirror is moved aside to <file>.disabled-by-kit-ci.
# Outside GitHub Actions on Linux it does nothing, so it never touches a developer's machine. APT_SOURCES_DIR and SUDO
# exist for ci-apt-ubuntu-only-test.sh.
set -euo pipefail

[ "${GITHUB_ACTIONS:-}" = true ] && [ "${RUNNER_OS:-}" = Linux ] || exit 0
dir="${APT_SOURCES_DIR:-/etc/apt/sources.list.d}"
sudo="${SUDO-sudo}"
[ -d "$dir" ] || exit 0

# Ubuntu's archive, its security and ports hosts, and the runner's mirror list (mirror+file:/etc/apt/apt-mirrors.txt).
ubuntu='(archive|security|ports)\.ubuntu\.com|azure\.archive\.ubuntu\.com|apt-mirrors\.txt'
shopt -s nullglob
for f in "$dir"/*.list "$dir"/*.sources; do
  if grep -qE "$ubuntu" "$f"; then continue; fi
  $sudo mv -- "$f" "$f.disabled-by-kit-ci"
  echo "ci-apt-ubuntu-only.sh: set aside ${f##*/}, which names no Ubuntu archive"
done
