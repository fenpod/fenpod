#!/usr/bin/env bash
# Cross-compile fenpod-agent for Windows guests.
#   ./scripts/build.sh              # Community (default)
#   ./scripts/build.sh pro          # Pro (-tags fenpod_pro); needs packages/fenpod-agent/pro
#   FENPOD_EDITION=pro ./scripts/build.sh
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DIST="$ROOT/dist"
EDITION="${1:-${FENPOD_EDITION:-community}}"
PRO_OVERLAY="${FENPOD_AGENT_PRO_OVERLAY:-$ROOT/pro}"
cd "$ROOT"
if [[ -x "$ROOT/scripts/build-ui-css.sh" ]]; then
  "$ROOT/scripts/build-ui-css.sh"
fi
mkdir -p "$DIST"
export CGO_ENABLED=0
export GOWORK=off

build_tags=()
case "$EDITION" in
  community|"")
    EDITION=community
    ;;
  pro)
    if [[ ! -f "$PRO_OVERLAY/agentregister/register.go" ]]; then
      echo "error: Pro agent overlay missing at $PRO_OVERLAY (sync from ../fenpod-pro)" >&2
      exit 1
    fi
    build_tags=(-tags fenpod_pro)
    ;;
  *)
    echo "usage: $0 [community|pro]" >&2
    exit 2
    ;;
esac

BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
GIT_COMMIT="$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
LDFLAGS="-s -w -X github.com/fenpod/fenpod/packages/fenpod-agent/internal/version.BuildTime=${BUILD_TIME} -X github.com/fenpod/fenpod/packages/fenpod-agent/internal/version.GitCommit=${GIT_COMMIT}"

echo "Building windows/amd64 ($EDITION ${GIT_COMMIT} @ ${BUILD_TIME})..."
GOOS=windows GOARCH=amd64 go build -trimpath ${build_tags[@]+"${build_tags[@]}"} -ldflags="$LDFLAGS" \
  -o "$DIST/fenpod-agent-windows-amd64.exe" "$ROOT/cmd/fenpod-agent"

echo "Building windows/arm64 ($EDITION ${GIT_COMMIT} @ ${BUILD_TIME})..."
GOOS=windows GOARCH=arm64 go build -trimpath ${build_tags[@]+"${build_tags[@]}"} -ldflags="$LDFLAGS" \
  -o "$DIST/fenpod-agent-windows-arm64.exe" "$ROOT/cmd/fenpod-agent"

echo "Running simulated upgrade tests..."
go test ./internal/platform/... -count=1 -run 'Upgrade|InstallUpgrade'
go test ./internal/tasks/... -count=1 -run 'AgentUpgrade'

# After windows builds, fail closed if a Darwin Mach-O was written to an *.exe path
# (mis-set GOOS has caused guest :8080 never to listen — hostfwd looks like tcp-hang).
for exe in "$DIST"/fenpod-agent-windows-*.exe; do
  [[ -f "$exe" ]] || continue
  if ! conf=$(file -b "$exe" 2>/dev/null); then
    continue
  fi
  case "$conf" in
    *PE32*|*PE32+*|*MS\ Windows*) ;;
    *)
      echo "ERROR: $exe is not a Windows PE binary ($conf)" >&2
      echo "Rebuild with GOOS=windows GOARCH=… (this script sets both)." >&2
      exit 1
      ;;
  esac
done

echo "Done:"
ls -la "$DIST"
