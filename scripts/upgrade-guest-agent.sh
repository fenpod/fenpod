#!/usr/bin/env bash
# Hot-upgrade fenpod-agent on a running guest (no PowerShell, no scratch reinstall).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

export FENPOD_AGENT_USE_TASKS="${FENPOD_AGENT_USE_TASKS:-1}"
export FENPOD_PROJECT_DIR="${FENPOD_PROJECT_DIR:-$REPO_ROOT/projects/test}"

# shellcheck source=scripts/lib/agent-binary.sh
source "$REPO_ROOT/scripts/lib/agent-binary.sh"
if [[ ! -f "${FENPOD_AGENT_BINARY:-}" ]]; then
  export FENPOD_AGENT_BINARY="$(fenpod_default_agent_binary "$REPO_ROOT")"
fi

if [[ ! -f "$FENPOD_AGENT_BINARY" ]]; then
  echo "Building fenpod-agent …" >&2
  (cd packages/fenpod-agent && ./scripts/build.sh)
fi

# Without a terminal the VM picker would wait on stdin forever; fail fast instead.
if [[ ! -t 0 ]]; then
  exec fenpod guest-agent upgrade --no-interactive "$@" < /dev/null
fi
exec fenpod guest-agent upgrade "$@"
