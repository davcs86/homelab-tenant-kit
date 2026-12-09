#!/usr/bin/env bash
# Records the compat wire's goldens into go/mcp/testdata/compat from MCP Python SDK 2.3.0 (tools/mcp-golden/server.py).
# Hand-run, with network access to PyPI; CI never runs it. Needs python3 (3.13, as requirements.txt was compiled).
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
out="$here/../../go/mcp/testdata/compat"
venv=$(mktemp -d)
trap 'rm -rf "$venv"' EXIT

python3 -m venv "$venv"
"$venv/bin/pip" install --quiet --require-hashes --no-deps -r "$here/requirements.txt"
rm -rf "$out"
"$venv/bin/python" -I "$here/record.py" "$out"
