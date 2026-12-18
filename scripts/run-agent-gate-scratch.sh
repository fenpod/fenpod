#!/usr/bin/env bash
# Full agent-first scratch gate: e2e from-scratch + apply-guest + §18.2 checklist.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

mkdir -p .cache/fenpod
LOG=".cache/fenpod/agent-gate-scratch-$(date +%Y%m%d-%H%M%S).log"
echo "$REPO_ROOT/$LOG" > .cache/fenpod/agent-gate-scratch-latest.log
echo "$$" > .cache/fenpod/agent-gate-scratch.pid

export FENPOD_AGENT_USE_TASKS="${FENPOD_AGENT_USE_TASKS:-1}"
export FENPOD_AGENT_TASKS_FALLBACK="${FENPOD_AGENT_TASKS_FALLBACK:-1}"
export FENPOD_PROJECT_DIR="${FENPOD_PROJECT_DIR:-$REPO_ROOT/projects/test}"
# shellcheck source=scripts/lib/agent-binary.sh
source "$REPO_ROOT/scripts/lib/agent-binary.sh"
export FENPOD_AGENT_BINARY="${FENPOD_AGENT_BINARY:-$(fenpod_default_agent_binary "$REPO_ROOT")}"
export FENPOD_HYPERVISOR=qemu

if [[ ! -f "$FENPOD_AGENT_BINARY" ]]; then
  echo "Building fenpod-agent …" | tee -a "$LOG"
  (cd packages/fenpod-agent && ./scripts/build.sh) 2>&1 | tee -a "$LOG"
fi


exec > >(tee -a "$LOG") 2>&1

echo "=== Agent scratch gate run started $(date -u +%Y-%m-%dT%H:%M:%SZ) pid=$$ ==="
echo "LOG=$REPO_ROOT/$LOG"
echo "FENPOD_AGENT_USE_TASKS=$FENPOD_AGENT_USE_TASKS FALLBACK=$FENPOD_AGENT_TASKS_FALLBACK"
echo "FENPOD_AGENT_BINARY=$FENPOD_AGENT_BINARY"
echo ""

./scripts/e2e-agent-qemu-local.sh --from-scratch --apply-guest

echo ""
echo "=== E2E complete; running agent gate checklist $(date -u +%Y-%m-%dT%H:%M:%SZ) ==="
./scripts/agent-gate-checklist.sh --vm-name "${VM_NAME:-fenpod-test-$(fenpod_guest_arch)}"

echo ""
echo "=== Agent scratch gate run finished OK $(date -u +%Y-%m-%dT%H:%M:%SZ) ==="
rm -f .cache/fenpod/agent-gate-scratch.pid
