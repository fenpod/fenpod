#!/usr/bin/env bash
# Point this repo at scripts/hooks/ (pre-commit runs validate-powershell.sh --staged).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
chmod +x "$ROOT/scripts/hooks/pre-commit" "$ROOT/scripts/validate-powershell.sh"
git -C "$ROOT" config core.hooksPath scripts/hooks
echo "Installed git hooksPath=scripts/hooks"
echo "Pre-commit will run: scripts/validate-powershell.sh --staged"
