#!/usr/bin/env bash
# Kit CI only: retry-on-go-network.sh [--clean <path>] -- <command>... runs a command that fetches Go modules (such as
# `tenantkit new`, whose last step is the new tenant's `go mod tidy`) and retries it only when it failed on a network
# fault reaching proxy.golang.org or sum.golang.org (an HTTP/2 stream reset, a timeout, a 5xx): up to four attempts,
# waiting 5, 15 and 45 s (RETRY_WAITS=<s>,<s>,<s>), removing <path> before each retry. Any other failure, a checksum
# mismatch above all, is not retried. A retry weakens no check: every attempt verifies sums as the first would, and
# this script never changes GOFLAGS, GONOSUMDB, GONOSUMCHECK, GOSUMDB or GOPROXY.
set -euo pipefail

usage="usage: retry-on-go-network.sh [--clean <path>] -- <command>... (RETRY_WAITS=<s>,<s>,<s>, default 5,15,45)"
clean=""
if [ "${1:-}" = --clean ]; then clean="${2:?$usage}"; shift 2; fi
# shellcheck disable=SC2015 # the last command runs when a test before it is false, as meant
[ "${1:-}" = -- ] && [ "$#" -ge 2 ] || { echo "$usage" >&2; exit 2; }
shift
IFS=, read -r -a waits <<<"${RETRY_WAITS:-5,15,45}"
[ "${#waits[@]}" -eq 3 ] || { echo "$usage" >&2; exit 2; }
for w in "${waits[@]}"; do [[ "$w" =~ ^[0-9]+$ ]] || { echo "$usage" >&2; exit 2; }; done
attempts=$((${#waits[@]} + 1))
out="$(mktemp)"
trap 'rm -f "$out"' EXIT

# A Go network fault: one of the Go module hosts, and a transport failure, in the same line. "checksum mismatch" and
# "SECURITY ERROR" are never one.
go_network_fault() {
  grep -E '(proxy|sum)\.golang\.org' "$out" | grep -v -E 'checksum mismatch|SECURITY ERROR' |
    grep -E 'stream error|INTERNAL_ERROR|connection reset|i/o timeout|TLS handshake timeout|unexpected EOF|EOF$|50[234] ' >/dev/null
}

attempt=1
while :; do
  code=0
  : >"$out"
  "$@" > >(tee -a "$out") 2> >(tee -a "$out" >&2) || code=$?
  wait
  [ "$code" -ne 0 ] || exit 0
  if ! go_network_fault; then exit "$code"; fi
  if [ "$attempt" -eq "$attempts" ]; then
    echo "retry-on-go-network.sh: $1 failed $attempts times on a Go network fault; the last output is above" >&2
    exit 1
  fi
  pause="${waits[$((attempt - 1))]}"
  attempt=$((attempt + 1))
  echo "retry-on-go-network.sh: a Go network fault; attempt $attempt of $attempts in $pause s" >&2
  [ -z "$clean" ] || rm -rf "$clean"
  sleep "$pause"
done
