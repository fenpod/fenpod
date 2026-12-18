#!/usr/bin/env bash
# Build fenpod-runtime-<version>.tar.gz: the guest assets the host binary needs at run time
# (the "harness root") plus the Windows guest agent exes. install.sh --release extracts it to
# ~/.fenpod/runtime/<version> and points ~/.fenpod/runtime/current at it; the binary falls back
# to that directory when FENPOD_HARNESS_ROOT is unset and no checkout is found.
#
#   FENPOD_VERSION=0.1.0 ./scripts/release-runtime-bundle.sh [OUT_DIR]
#
# Agent exes are taken from packages/fenpod-agent/dist (built when missing, or always with
# FENPOD_BUILD_AGENT=1).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${FENPOD_VERSION:-}"
VERSION="${VERSION#v}"
[[ -n "${VERSION}" ]] || { echo "error: FENPOD_VERSION is required (e.g. 0.1.0)" >&2; exit 2; }
OUT_DIR="${1:-${FENPOD_RELEASE_DIST:-$REPO_ROOT/dist/release}}"
mkdir -p "${OUT_DIR}"
OUT_DIR="$(cd "${OUT_DIR}" && pwd)"

# Tracked paths resolved under the harness root by the Go host (see internal/paths callers):
#   packages/windows-vm      manifests, catalog (+sig), templates, scripts, probes, recipes
#   packages/fenpod/share    JSON schemas, install-phase templates, signing docs
#   examples                 demo state / catalog examples
#   projects                 sample projects (dev-minimal, ...)
RUNTIME_PATHS=(
  packages/windows-vm
  packages/fenpod/share
  examples
  projects
  LICENSE
  NOTICE
)

AGENT_DIST="${REPO_ROOT}/packages/fenpod-agent/dist"
agent_exes=(fenpod-agent-windows-amd64.exe fenpod-agent-windows-arm64.exe)
need_agent="${FENPOD_BUILD_AGENT:-0}"
for exe in "${agent_exes[@]}"; do
  [[ -f "${AGENT_DIST}/${exe}" ]] || need_agent=1
done
if [[ "${need_agent}" == "1" ]]; then
  echo "Building Windows guest agent…"
  "${REPO_ROOT}/packages/fenpod-agent/scripts/build.sh" community
fi

STAGE="$(mktemp -d "${TMPDIR:-/tmp}/fenpod-runtime.XXXXXX")"
trap 'rm -rf "${STAGE}"' EXIT
ROOT_NAME="fenpod-runtime-${VERSION}"
DEST="${STAGE}/${ROOT_NAME}"
mkdir -p "${DEST}"

# Only git-tracked files (no local ISOs, caches or secrets).
while IFS= read -r -d '' f; do
  mkdir -p "${DEST}/$(dirname "$f")"
  cp -p "${REPO_ROOT}/$f" "${DEST}/$f"
done < <(git -C "${REPO_ROOT}" ls-files -z -- "${RUNTIME_PATHS[@]}")

mkdir -p "${DEST}/packages/fenpod-agent/dist"
for exe in "${agent_exes[@]}"; do
  cp "${AGENT_DIST}/${exe}" "${DEST}/packages/fenpod-agent/dist/${exe}"
done

GIT_COMMIT="$(git -C "${REPO_ROOT}" rev-parse --short HEAD 2>/dev/null || echo unknown)"
printf '%s\n' "${VERSION}" > "${DEST}/VERSION"
cat > "${DEST}/RUNTIME.md" <<NOTE
fenpod runtime ${VERSION} (commit ${GIT_COMMIT})

Guest assets and Windows guest agents used by the fenpod host binary. Installed by
install.sh --release to ~/.fenpod/runtime/${VERSION} (symlinked as ~/.fenpod/runtime/current).
Do not edit in place; developers point FENPOD_HARNESS_ROOT at a git checkout instead.
NOTE

[[ -f "${DEST}/packages/windows-vm/image-manifest.json" ]] || { echo "error: harness marker missing" >&2; exit 1; }

TARBALL="${OUT_DIR}/${ROOT_NAME}.tar.gz"
# Reproducible-ish: sorted names, fixed owner, mtime from the commit (GNU tar).
MTIME="$(git -C "${REPO_ROOT}" log -1 --format=%cI 2>/dev/null || date -u +%Y-%m-%dT%H:%M:%SZ)"
tar -C "${STAGE}" --sort=name --owner=0 --group=0 --numeric-owner --mtime="${MTIME}" \
  -czf "${TARBALL}" "${ROOT_NAME}"
echo "Wrote ${TARBALL} ($(du -h "${TARBALL}" | cut -f1))"
