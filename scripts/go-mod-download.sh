#!/usr/bin/env bash
# Kit CI only: go-mod-download.sh <module dir>... downloads each Go module's dependencies before the first Go command
# that needs them, so a transient proxy.golang.org or sum.golang.org failure (an HTTP/2 stream reset) costs a retry,
# not the job. For each directory, in order: `go -C <dir> mod download`, up to four attempts, waiting 5, 15 and 45 s
# between them (GO_MOD_DOWNLOAD_WAITS=<s>,<s>,<s> changes the waits); then `go -C <dir> mod verify`, once.
# A retry weakens no check: go mod download checks every module it fetches against go.sum, and the checksum database
# for one go.sum lacks, and go mod verify re-checks the module cache against go.sum. This script never changes GOFLAGS,
# GONOSUMDB, GONOSUMCHECK, GOSUMDB or GOPROXY. The fourth failure, or a verify failure, exits 1 with its error.
set -euo pipefail

usage="usage: go-mod-download.sh <module dir>... (GO_MOD_DOWNLOAD_WAITS=<s>,<s>,<s>, default 5,15,45)"
[ "$#" -gt 0 ] || { echo "$usage" >&2; exit 2; }
IFS=, read -r -a waits <<<"${GO_MOD_DOWNLOAD_WAITS:-5,15,45}"
[ "${#waits[@]}" -eq 3 ] || { echo "$usage" >&2; exit 2; }
for w in "${waits[@]}"; do [[ "$w" =~ ^[0-9]+$ ]] || { echo "$usage" >&2; exit 2; }; done
attempts=$((${#waits[@]} + 1))
err="$(mktemp)"
trap 'rm -f "$err"' EXIT

for dir in "$@"; do
  attempt=1
  until go -C "$dir" mod download 2>"$err"; do
    if [ "$attempt" -eq "$attempts" ]; then
      echo "go-mod-download.sh: $dir: go mod download failed $attempts times; the last error:" >&2
      cat "$err" >&2
      exit 1
    fi
    pause="${waits[$((attempt - 1))]}"
    echo "go-mod-download.sh: $dir: go mod download attempt $attempt of $attempts failed; again in $pause s:" >&2
    cat "$err" >&2
    sleep "$pause"
    attempt=$((attempt + 1))
  done
  cat "$err" >&2
  go -C "$dir" mod verify
done
