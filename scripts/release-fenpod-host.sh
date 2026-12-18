#!/usr/bin/env bash
# Cross-compile Go fenpod host CLI for GitHub Releases (Phase 6 R1 artifact).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="${FENPOD_HOST_DIST:-$REPO_ROOT/dist/fenpod-host}"
mkdir -p "$DIST"

if ! command -v go >/dev/null 2>&1; then
  echo "error: go not found" >&2
  exit 1
fi

BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
GIT_COMMIT="$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
# Optional: FENPOD_PRO_INFO_URL (Pro gate link), FENPOD_EXTRA_LDFLAGS (overlay build values).
# FENPOD_VERSION (e.g. 0.1.0 or v0.1.0) is injected into `fenpod version` via main.version.
VERSION="${FENPOD_VERSION:-}"
VERSION="${VERSION#v}"
LDFLAGS="-s -w ${VERSION:+-X main.version=$VERSION} ${FENPOD_PRO_INFO_URL:+-X main.ProInfoURL=$FENPOD_PRO_INFO_URL} ${FENPOD_EXTRA_LDFLAGS:-}"

targets=(
  "darwin arm64"
  "darwin amd64"
  "linux amd64"
  "linux arm64"
)

echo "Building fenpod host (${GIT_COMMIT} @ ${BUILD_TIME}) → $DIST"
cd "$REPO_ROOT/packages/fenpod"
for pair in "${targets[@]}"; do
  # shellcheck disable=SC2086
  set -- $pair
  goos="$1"
  goarch="$2"
  out="$DIST/fenpod-${goos}-${goarch}"
  echo "  $goos/$goarch → $(basename "$out")"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -trimpath -ldflags="$LDFLAGS" -o "$out" ./cmd/fenpod
done

echo "Writing SHA-256 checksums…"
(
  cd "$DIST"
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 fenpod-* > SHA256SUMS
  else
    sha256sum fenpod-* > SHA256SUMS
  fi
)

echo "Done:"
ls -la "$DIST"
# Smoke the host-native binary when present
native="$DIST/fenpod-$(go env GOOS)-$(go env GOARCH)"
if [[ -x "$native" ]]; then
  "$native" version --format json || true
fi
cat "$DIST/SHA256SUMS"
