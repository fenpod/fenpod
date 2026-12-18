#!/usr/bin/env bash
# Full validation: ASCII + pwsh parse for all guest .ps1/.cmd (CI and local).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
if ! command -v pwsh >/dev/null 2>&1; then
  echo "pwsh not found — install PowerShell 7+:" >&2
  echo "  macOS:   brew install powershell" >&2
  echo "  Ubuntu:  https://learn.microsoft.com/en-us/powershell/scripting/install/install-ubuntu" >&2
  exit 1
fi
export FENPOD_REQUIRE_PWSH=1
exec "$ROOT/scripts/validate-powershell.sh" --all "$@"
