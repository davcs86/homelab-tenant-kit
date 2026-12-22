#!/usr/bin/env bash
# Every job that runs steps has timeout-minutes: without one a hung job holds a runner for GitHub's 360 minutes.
# A job that calls a workflow (uses:) cannot carry one and is skipped.
set -euo pipefail
cd "$(dirname "$0")/.."
missing="$(awk '
  FNR == 1 { flush(); in_jobs = 0; job = "" }
  /^jobs:/ { in_jobs = 1; next }
  in_jobs && /^  [A-Za-z0-9_-]+:[[:space:]]*$/ { flush(); job = $1; sub(/:$/, "", job); runs = 0; timeout = 0; file = FILENAME; next }
  job != "" && /^    runs-on:/ { runs = 1 }
  job != "" && /^    timeout-minutes: [0-9]+/ { timeout = 1 }
  END { flush() }
  function flush() { if (job != "" && runs && !timeout) print file ": " job; job = "" }
' .github/workflows/*.yml)"
if [ -n "$missing" ]; then
  echo "FAIL jobs without timeout-minutes:" >&2
  echo "$missing" >&2
  exit 1
fi
echo "PASS every job that runs steps has a timeout"
