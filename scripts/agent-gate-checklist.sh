#!/usr/bin/env bash
# §18.2 agent VM validation checklist (automated subset + manual reminders).
# Implemented in Go: fenpod agent-gate-checklist (packages/fenpod/internal/agentgate).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"
exec "$REPO_ROOT/scripts/fenpod" agent-gate-checklist "$@"
