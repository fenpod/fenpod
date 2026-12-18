#!/usr/bin/env bash
# Build every GitHub Release asset for one version into a single directory:
#   fenpod-<os>-<arch>               host CLI (darwin/linux × amd64/arm64)
#   fenpod-runtime-<version>.tar.gz  guest assets + Windows agent exes (harness root)
#   SHA256SUMS                       one checksum file covering all of the above
#
#   FENPOD_VERSION=v0.1.0 ./scripts/release-assets.sh [OUT_DIR]   # default dist/release
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${FENPOD_VERSION:-}"
VERSION="${VERSION#v}"
[[ -n "${VERSION}" ]] || { echo "error: FENPOD_VERSION is required (e.g. v0.1.0)" >&2; exit 2; }
OUT_DIR="${1:-$REPO_ROOT/dist/release}"
rm -rf "${OUT_DIR}"
mkdir -p "${OUT_DIR}"
OUT_DIR="$(cd "${OUT_DIR}" && pwd)"

FENPOD_VERSION="${VERSION}" FENPOD_HOST_DIST="${OUT_DIR}" "${REPO_ROOT}/scripts/release-fenpod-host.sh"
FENPOD_VERSION="${VERSION}" FENPOD_BUILD_AGENT=1 "${REPO_ROOT}/scripts/release-runtime-bundle.sh" "${OUT_DIR}"

(
  cd "${OUT_DIR}"
  rm -f SHA256SUMS
  files=(fenpod-darwin-amd64 fenpod-darwin-arm64 fenpod-linux-amd64 fenpod-linux-arm64 "fenpod-runtime-${VERSION}.tar.gz")
  for f in "${files[@]}"; do [[ -f "$f" ]] || { echo "error: missing asset $f" >&2; exit 1; }; done
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "${files[@]}" > SHA256SUMS
  else shasum -a 256 "${files[@]}" > SHA256SUMS; fi
)
echo "Release assets (${VERSION}) in ${OUT_DIR}:"
ls -la "${OUT_DIR}"
cat "${OUT_DIR}/SHA256SUMS"
