#!/usr/bin/env bash
# Build Fenpod Community or Pro host binaries.
#   ./scripts/release-edition.sh community
#   ./scripts/release-edition.sh pro   # requires packages/fenpod/pro (private overlay)
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
EDITION="${1:-community}"
DIST="${FENPOD_HOST_DIST:-$REPO_ROOT/dist/fenpod-host}"
PRO_OVERLAY="${FENPOD_PRO_OVERLAY:-$REPO_ROOT/packages/fenpod/pro}"

mkdir -p "$DIST"

if ! command -v go >/dev/null 2>&1; then
  echo "error: go not found" >&2
  exit 1
fi

BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
GIT_COMMIT="$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo unknown)"
# Optional: FENPOD_PRO_INFO_URL (Pro gate link), FENPOD_EXTRA_LDFLAGS (overlay build values).
LDFLAGS="-s -w ${FENPOD_PRO_INFO_URL:+-X main.ProInfoURL=$FENPOD_PRO_INFO_URL} ${FENPOD_EXTRA_LDFLAGS:-}"

targets=(
  "darwin arm64"
  "darwin amd64"
  "linux amd64"
  "linux arm64"
)

build_tags=()
case "$EDITION" in
  community)
    echo "Building Fenpod Community (${GIT_COMMIT} @ ${BUILD_TIME}) → $DIST"
    ;;
  pro)
    if [[ ! -f "$PRO_OVERLAY/register/register.go" ]]; then
      echo "error: Pro overlay missing at $PRO_OVERLAY (copy from private fenpod-pro repo)" >&2
      echo "hint: ./scripts/sync-pro-overlay.sh pull   # defaults to ../fenpod-pro" >&2
      exit 1
    fi
    echo "Building Fenpod Pro (${GIT_COMMIT} @ ${BUILD_TIME}) → $DIST"
    echo "note: Pro features enable with a valid license or FENPOD_PRO_DEV=1 (expired → Community fallback)"
    build_tags=(-tags fenpod_pro)
    ;;
  *)
    echo "usage: $0 community|pro" >&2
    exit 2
    ;;
esac

export GOWORK=off
cd "$REPO_ROOT/packages/fenpod"
for pair in "${targets[@]}"; do
  # shellcheck disable=SC2086
  set -- $pair
  goos="$1"
  goarch="$2"
  name="fenpod"
  if [[ "$EDITION" == "pro" ]]; then
    name="fenpod-pro"
  fi
  out="$DIST/${name}-${goos}-${goarch}"
  echo "  $goos/$goarch → $(basename "$out")"
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath ${build_tags[@]+"${build_tags[@]}"} -ldflags="$LDFLAGS" -o "$out" ./cmd/fenpod
done

echo "Writing SHA-256 checksums…"
(
  cd "$DIST"
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 fenpod* > SHA256SUMS
  else
    sha256sum fenpod* > SHA256SUMS
  fi
)

echo "Building guest agent ($EDITION)…"
FENPOD_EDITION="$EDITION" "$REPO_ROOT/packages/fenpod-agent/scripts/build.sh" "$EDITION"

if [[ "$EDITION" == "pro" ]]; then
  # Ship the customer install helper next to release assets.
  installer="$REPO_ROOT/packaging/install-pro.sh"
  # The synced overlay may ship its own installer.
  [[ -f "$REPO_ROOT/packages/fenpod/pro/dist/install-pro.sh" ]] && installer="$REPO_ROOT/packages/fenpod/pro/dist/install-pro.sh"
  cp "$installer" "$DIST/install-pro.sh"
  chmod 755 "$DIST/install-pro.sh"
  cat >"$DIST/README-PRO.txt" <<EOF
Fenpod Pro host binaries (${GIT_COMMIT})

1. Pick the asset for your host (fenpod-pro-<os>-<arch>).
2. Install over Community fenpod (same command name):

     ./install-pro.sh ./fenpod-pro-\$(uname -s | tr '[:upper:]' '[:lower:]')-… \\
       --license ./license.json

   Or: ./install-pro.sh --from-dir . --license ./license.json

3. Confirm: fenpod version --format json
   → edition:pro, pro_binary:true when the license is valid.
   Expired/missing license → Community fallback in the same binary.
EOF
fi

echo "Done ($EDITION):"
ls -la "$DIST"
native_name="fenpod"
[[ "$EDITION" == "pro" ]] && native_name="fenpod-pro"
native="$DIST/${native_name}-$(go env GOOS)-$(go env GOARCH)"
if [[ -x "$native" ]]; then
  "$native" version --format json || true
fi
