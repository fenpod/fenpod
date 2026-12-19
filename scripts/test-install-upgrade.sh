#!/usr/bin/env bash
# Check that a release install keeps downloads and caches across an upgrade.
#
# Serves a fake release from a local web server, installs it over a pretend older
# install that kept its data inside the versioned runtime folder, and checks that
# every file is still reachable: through the new version, and through the old
# paths (VMs remember absolute paths of their install images).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/fenpod-install-test.XXXXXX")"
SERVER_PID=""
cleanup() {
  [[ -n "${SERVER_PID}" ]] && kill "${SERVER_PID}" 2>/dev/null || true
  rm -rf "${WORK}"
}
trap cleanup EXIT

fail() { echo "FAIL: $*" >&2; exit 1; }
expect_content() { # path expected
  [[ -f "$1" ]] || fail "missing $1"
  [[ "$(cat "$1")" == "$2" ]] || fail "$1 holds '$(cat "$1")', want '$2'"
}

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "skip: unknown architecture $(uname -m)"; exit 0 ;;
esac

# --- a fake release: a stand-in binary and a minimal runtime bundle -------------
rel="${WORK}/rel/download/v9.9.9"
mkdir -p "${rel}" "${WORK}/src/fenpod-runtime-9.9.9/packages/windows-vm/iso-drop"
printf '#!/bin/sh\necho fenpod-test-binary\n' > "${rel}/fenpod-${os}-${arch}"
echo '{"version":1,"images":[]}' > "${WORK}/src/fenpod-runtime-9.9.9/packages/windows-vm/image-manifest.json"
echo bundle-readme > "${WORK}/src/fenpod-runtime-9.9.9/packages/windows-vm/iso-drop/README.txt"
tar -czf "${rel}/fenpod-runtime-9.9.9.tar.gz" -C "${WORK}/src" fenpod-runtime-9.9.9
if command -v sha256sum >/dev/null 2>&1; then
  (cd "${rel}" && sha256sum "fenpod-${os}-${arch}" fenpod-runtime-9.9.9.tar.gz > SHA256SUMS)
else
  (cd "${rel}" && shasum -a 256 "fenpod-${os}-${arch}" fenpod-runtime-9.9.9.tar.gz > SHA256SUMS)
fi

# --- an older install with its data inside the runtime folder -------------------
home="${WORK}/home"
old="${home}/.fenpod/runtime/0.1.1"
mkdir -p "${old}/packages/windows-vm/iso-drop" "${old}/packages/windows-vm/cache" "${old}/.cache/fenpod/catalogs"
echo '{"version":1,"images":[]}' > "${old}/packages/windows-vm/image-manifest.json"
echo WINDOWS-ISO > "${old}/packages/windows-vm/iso-drop/Win11.iso"
echo user-readme > "${old}/packages/windows-vm/iso-drop/README.txt"
echo INSTALL-IMAGE > "${old}/packages/windows-vm/cache/fenpod-install-abc.iso"
echo hidden > "${old}/packages/windows-vm/cache/.state"
echo catalog > "${old}/.cache/fenpod/catalogs/x.json"
ln -s 0.1.1 "${home}/.fenpod/runtime/current"

# --- serve and install ----------------------------------------------------------
port="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
python3 -m http.server "${port}" --bind 127.0.0.1 --directory "${WORK}/rel" >/dev/null 2>&1 &
SERVER_PID=$!
for _ in $(seq 1 50); do
  curl -fsS "http://127.0.0.1:${port}/download/v9.9.9/SHA256SUMS" >/dev/null 2>&1 && break
  sleep 0.1
done

install() { # [tag]
  HOME="${home}" FENPOD_HOME="" WITH_HOST_TOOLS=0 NO_COLOR=1 \
    FENPOD_RELEASES_BASE_URL="http://127.0.0.1:${port}" FENPOD_RELEASE_TAG="${1:-v9.9.9}" \
    bash "${REPO_ROOT}/packaging/install.sh" --release >"${WORK}/install.log" 2>&1 \
    || { cat "${WORK}/install.log" >&2; fail "install.sh --release failed"; }
}
install

rt="${home}/.fenpod/runtime"
data="${home}/.fenpod/data"
[[ "$(readlink "${rt}/current")" == "9.9.9" ]] || fail "current does not point to 9.9.9"

# Data sits in one place outside the versions...
expect_content "${data}/iso-drop/Win11.iso" WINDOWS-ISO
expect_content "${data}/windows-vm-cache/fenpod-install-abc.iso" INSTALL-IMAGE
expect_content "${data}/windows-vm-cache/.state" hidden
expect_content "${data}/host-cache/fenpod/catalogs/x.json" catalog
# ...the user's file wins over the bundle's file of the same name...
expect_content "${data}/iso-drop/README.txt" user-readme
# ...and is reachable through the new version and through the old paths.
for v in 9.9.9 0.1.1 current; do
  expect_content "${rt}/${v}/packages/windows-vm/iso-drop/Win11.iso" WINDOWS-ISO
  expect_content "${rt}/${v}/packages/windows-vm/cache/fenpod-install-abc.iso" INSTALL-IMAGE
  expect_content "${rt}/${v}/.cache/fenpod/catalogs/x.json" catalog
  [[ -L "${rt}/${v}/packages/windows-vm/cache" ]] || fail "${v}: cache is not a link"
done
[[ ! -e "${rt}/9.9.9/packages/windows-vm/iso-drop.previous" ]] || fail "bundle leftovers kept in the new version"

# Installing the same version again must not lose anything either.
echo LATER-DOWNLOAD > "${rt}/current/packages/windows-vm/iso-drop/Server2025.iso"
install
expect_content "${data}/iso-drop/Server2025.iso" LATER-DOWNLOAD
expect_content "${rt}/current/packages/windows-vm/iso-drop/Win11.iso" WINDOWS-ISO
expect_content "${rt}/current/packages/windows-vm/image-manifest.json" '{"version":1,"images":[]}'

# --- two older versions with the same file names: the current one must win -------
# Reinstalling the version "current" points to must keep its own files, and the
# other version's files must survive outside every runtime folder.
home="${WORK}/home2"
rt="${home}/.fenpod/runtime"
data="${home}/.fenpod/data"
for v in 9.9.8 9.9.9; do
  mkdir -p "${rt}/${v}/packages/windows-vm/iso-drop" "${rt}/${v}/packages/windows-vm/cache"
  echo '{"version":1,"images":[]}' > "${rt}/${v}/packages/windows-vm/image-manifest.json"
  echo "ISO-${v}" > "${rt}/${v}/packages/windows-vm/iso-drop/Win11_arm64.iso"
  echo "IMG-${v}" > "${rt}/${v}/packages/windows-vm/cache/fenpod-install-x.iso"
done
ln -s 9.9.9 "${rt}/current"
install v9.9.9
expect_content "${data}/iso-drop/Win11_arm64.iso" ISO-9.9.9
expect_content "${data}/windows-vm-cache/fenpod-install-x.iso" IMG-9.9.9
expect_content "${rt}/current/packages/windows-vm/iso-drop/Win11_arm64.iso" ISO-9.9.9
expect_content "${data}/.previous-9.9.8/iso-drop/Win11_arm64.iso" ISO-9.9.8
expect_content "${data}/.previous-9.9.8/windows-vm-cache/fenpod-install-x.iso" IMG-9.9.8
[[ ! -e "${rt}/9.9.8/packages/windows-vm/iso-drop.previous" ]] || fail "leftovers kept inside 9.9.8"

echo "ok: downloads and caches survive an upgrade and a reinstall"
