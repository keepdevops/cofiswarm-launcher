#!/usr/bin/env bash
# Smoke: brewctl must parse without importing missing orchestration.*.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BREWCTL="${ROOT}/scripts/brewctl"

[[ -x "$BREWCTL" ]] || chmod +x "$BREWCTL"

"$BREWCTL" --help >/dev/null
"$BREWCTL" up --help >/dev/null
"$BREWCTL" down --help >/dev/null
"$BREWCTL" check --help >/dev/null
"$BREWCTL" launch --help >/dev/null
"$BREWCTL" shutdown --help >/dev/null
"$BREWCTL" rag --help >/dev/null
"$BREWCTL" agents --help >/dev/null

# check must not crash (may find zero processes)
"$BREWCTL" check >/dev/null

# obsolete rag/agents exit nonzero with a clear message, not an ImportError
set +e
out="$("$BREWCTL" rag health 2>&1)"
rc=$?
set -e
[[ "$rc" -ne 0 ]] || { echo "expected rag health to fail as obsolete"; exit 1; }
echo "$out" | grep -qi 'obsolete\|cofiswarm-rag' || {
  echo "rag health missing migration hint:"; echo "$out"; exit 1
}

set +e
out="$("$BREWCTL" agents 2>&1)"
rc=$?
set -e
[[ "$rc" -ne 0 ]] || { echo "expected agents to fail as obsolete"; exit 1; }
echo "$out" | grep -qi 'obsolete\|agent-registry\|configure' || {
  echo "agents missing migration hint:"; echo "$out"; exit 1
}

# Delegate up/down through the Go launcher in dry-run (needs make build)
make -C "$ROOT" build >/dev/null
"$BREWCTL" --dry-run --profile 8gb up 2>&1 | grep -q 'docker compose'
"$BREWCTL" --dry-run --profile 8gb down 2>&1 | grep -q 'docker compose'
"$BREWCTL" --dry-run --profile 8gb launch 2>&1 | grep -q 'docker compose'
"$BREWCTL" --dry-run --profile 8gb shutdown 2>&1 | grep -q 'docker compose'

echo "ok: brewctl smoke"
