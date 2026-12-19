#!/usr/bin/env bash
# Agent-first QEMU e2e: structured Go tasks + agent HTTP backend (§18.2 validation path).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

STRICT=0
DELEGATE_ARGS=()

usage() {
  cat <<'USAGE'
Usage: scripts/e2e-agent-qemu-local.sh [OPTIONS]

  Runs QEMU e2e with:
    FENPOD_AGENT_USE_TASKS=1
    FENPOD_AGENT_REQUIRED=1

Options:
  --strict             Set FENPOD_AGENT_TASKS_FALLBACK=0
  -h, --help           Show this help

Forwarded to scripts/e2e-qemu-local.sh (e.g. --preflight, --from-scratch, --apply-guest, --teardown).

Environment (forwarded):
  FENPOD_E2E_ALLOW_DESTROY=1   Required for --from-scratch/--teardown

G3.6 preflight (no wipe):
  ./scripts/e2e-agent-qemu-local.sh --preflight
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --strict) STRICT=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) DELEGATE_ARGS+=("$1"); shift ;;
  esac
done

export FENPOD_AGENT_USE_TASKS=1
export FENPOD_AGENT_REQUIRED=1
if [[ "$STRICT" -eq 1 ]]; then
  export FENPOD_AGENT_TASKS_FALLBACK=0
else
  export FENPOD_AGENT_TASKS_FALLBACK="${FENPOD_AGENT_TASKS_FALLBACK:-1}"
fi

echo "Agent e2e: FENPOD_AGENT_USE_TASKS=$FENPOD_AGENT_USE_TASKS FALLBACK=$FENPOD_AGENT_TASKS_FALLBACK"
echo "Building fenpod-agent for provisioning ISO (upgrade path unchanged: guest-agent upgrade)…"
"$REPO_ROOT/packages/fenpod-agent/scripts/build.sh"

exec "$REPO_ROOT/scripts/e2e-qemu-local.sh" ${DELEGATE_ARGS[@]+"${DELEGATE_ARGS[@]}"}
