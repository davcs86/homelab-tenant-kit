#!/usr/bin/env bash
# Kit CI and kit scripts: docker-pull.sh [--platform <p>] [-f <Dockerfile>]... [<image>]... puts each image, and each
# base image a Dockerfile's FROM lines name, in the image store, so a `docker build` or `docker run` after it pulls
# nothing. An image already there is not pulled again: every image the kit's CI names pins a digest. A pull that fails
# on a transient registry fault (a 5xx, a 429, a timeout, a reset connection) is retried: up to four attempts, waiting
# 5, 15 and 45 s (RETRY_WAITS=<s>,<s>,<s>). Any other failure, an unknown manifest, a denied pull or a digest mismatch
# above all, is not. A retry weakens no check: the daemon verifies what it pulls against the digest the reference pins.
set -euo pipefail

usage="usage: docker-pull.sh [--platform <p>] [-f <Dockerfile>]... [<image>]... (RETRY_WAITS=<s>,<s>,<s>, default 5,15,45)"
IFS=, read -r -a waits <<<"${RETRY_WAITS:-5,15,45}"
[ "${#waits[@]}" -eq 3 ] || { echo "$usage" >&2; exit 2; }
for w in "${waits[@]}"; do [[ "$w" =~ ^[0-9]+$ ]] || { echo "$usage" >&2; exit 2; }; done
attempts=$((${#waits[@]} + 1))

# from_images <Dockerfile>: the images its FROM lines name, less scratch and the names of its own earlier stages.
from_images() {
  local kw ref as name stages=" scratch "
  # shellcheck disable=SC2034 # kw is the FROM keyword itself
  while read -r kw ref as name _; do
    [[ "$stages" == *" $ref "* ]] || echo "$ref"
    if [[ "${as,,}" == as ]] && [ -n "$name" ]; then stages+="$name "; fi
  done < <(grep -iE '^[[:space:]]*FROM[[:space:]]' "$1" | sed -E 's/--[a-z]+=[^ ]+ //g')
}

platform=()
images=()
while [ "$#" -gt 0 ]; do
  case "$1" in
    --platform) platform=(--platform "${2:?$usage}"); shift 2 ;;
    -f) [ -f "${2:?$usage}" ] || { echo "docker-pull.sh: no Dockerfile at $2" >&2; exit 2; }
      mapfile -t -O "${#images[@]}" images < <(from_images "$2"); shift 2 ;;
    -*) echo "$usage" >&2; exit 2 ;;
    *) images+=("$1"); shift ;;
  esac
done
[ "${#images[@]}" -gt 0 ] || { echo "$usage" >&2; exit 2; }

# A transient registry fault: a server error, a rate limit or a broken transport, and none of the answers that say the
# image is not there or not ours to pull.
transient() {
  ! grep -q -i -E 'manifest unknown|not found|pull access denied|unauthorized|does not match|digest mismatch' <<<"$1" &&
    grep -q -E 'status: 5[0-9][0-9]|status code 5[0-9][0-9]|Internal Server Error|Bad Gateway|Service Unavailable|Gateway Timeout|toomanyrequests|TLS handshake timeout|i/o timeout|connection reset by peer|unexpected EOF|context deadline exceeded|Client\.Timeout exceeded' <<<"$1"
}

for image in $(printf '%s\n' "${images[@]}" | sort -u); do
  docker image inspect "$image" >/dev/null 2>&1 && continue
  attempt=1
  while :; do
    code=0
    out="$(docker pull -q "${platform[@]}" "$image" 2>&1)" || code=$?
    [ "$code" -ne 0 ] || break
    echo "$out" >&2
    transient "$out" || exit "$code"
    if [ "$attempt" -eq "$attempts" ]; then
      echo "docker-pull.sh: $image failed $attempts times on a transient registry fault; the last output is above" >&2
      exit 1
    fi
    pause="${waits[$((attempt - 1))]}"
    attempt=$((attempt + 1))
    echo "docker-pull.sh: a transient registry fault pulling $image; attempt $attempt of $attempts in $pause s" >&2
    sleep "$pause"
  done
done
