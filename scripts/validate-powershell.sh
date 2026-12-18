#!/usr/bin/env bash
# Validate .ps1/.cmd: ASCII-only (no BOM) + pwsh parse for PowerShell.
# Agents: run after editing guest scripts. Pre-commit: --staged.
# Implemented in Go: fenpod validate-powershell (see packages/fenpod/internal/pwshvalidate).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
exec "$ROOT/scripts/fenpod" validate-powershell --repo-root "$ROOT" "$@"
