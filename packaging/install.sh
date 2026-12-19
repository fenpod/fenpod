#!/usr/bin/env bash
# Canonical fenpod host CLI installer (Go binary only).
# Public entrypoint: repo-root ./install.sh (thin wrapper -> this file).
#
# From a clone:
#   ./install.sh                        # CLI + qemu/xorriso/p7zip when missing
#   ./install.sh --skip-host-tools      # CLI only (CI / offline)
#   ./install.sh --go | --release | --from-dir dist/fenpod-host
#
# Remote (release binary; falls back to a shallow clone + Go build):
#   curl -fsSL https://raw.githubusercontent.com/fenpod/fenpod/main/install.sh | bash
#
# Does not install Windows ISOs or create a VM.

set -euo pipefail

# --- Portable UI (NO_COLOR / non-TTY safe) ------------------------------------
source_ui_lib() {
  local root="${1:-}"
  local cand script_dir
  script_dir="$(cd "$(dirname "${BASH_SOURCE[0]:-.}")" 2>/dev/null && pwd || true)"
  for cand in \
    "${script_dir}/lib/ui.sh" \
    "${root}/packaging/lib/ui.sh" \
    "./packaging/lib/ui.sh"; do
    if [[ -n "${cand}" && -f "${cand}" ]]; then
      # shellcheck disable=SC1090
      source "${cand}"
      ui_init
      return 0
    fi
  done
  return 1
}

if ! source_ui_lib ""; then
  ui_init() { :; }
  ui_blank() { printf '\n'; }
  ui_banner() { printf '%s\n' "$1"; [[ -n "${2:-}" ]] && printf '%s\n' "$2"; }
  ui_section() { ui_blank; printf '== %s\n' "$1"; }
  ui_step() { printf '> %s\n' "$1"; }
  ui_ok() { printf 'OK %s\n' "$1"; }
  ui_warn() { printf 'WARN %s\n' "$1" >&2; }
  ui_err() { printf 'ERROR %s\n' "$1" >&2; }
  ui_info() { printf '  %s\n' "$1"; }
  ui_kv() { printf '  %s: %s\n' "$1" "$2"; }
  ui_box_begin() { [[ -n "${1:-}" ]] && printf '%s\n' "$1"; }
  ui_box_line() { printf '  %s\n' "$1"; }
  ui_box_end() { :; }
  ui_done() { ui_blank; printf 'Done: %s\n' "$1"; }
  ui_next_steps() { ui_section "Next steps"; while [[ $# -gt 0 ]]; do printf '    %s\n' "$1"; shift; done; }
  ui_rule() { printf '%s\n' '----------------------------------------------------------------'; }
fi
ui_init

UPSTREAM_GIT_URL="${FENPOD_UPSTREAM_GIT_URL:-https://github.com/fenpod/fenpod.git}"
RELEASES_BASE_URL="${FENPOD_RELEASES_BASE_URL:-https://github.com/fenpod/fenpod/releases}"

usage() {
  cat <<'EOF'
fenpod CLI installer (Go host binary; no Python required).

Examples:
  ./install.sh                                # CLI + host tools when missing (preferred)
  ./install.sh --skip-host-tools              # CLI only
  ./packaging/install.sh                      # same (canonical implementation)
  ./install.sh --go                           # build from this checkout (needs go)
  ./install.sh --release                      # download the Community release binary
  ./install.sh --from-dir dist/fenpod-host    # install a locally built release binary
  ./install.sh --bin-dir /tmp/fenpod-bin --skip-host-tools
  curl -fsSL https://raw.githubusercontent.com/fenpod/fenpod/main/install.sh | bash

Source selection (default):
  - checkout + go on PATH  -> build with ./scripts/build-fenpod.sh (Pro-capable when the
                              Pro overlay is synced; Community behaviour without a license)
  - otherwise              -> download fenpod-<os>-<arch> + fenpod-runtime-<version>.tar.gz
                              from GitHub Releases (verified against SHA256SUMS)
  - no release asset       -> shallow git clone + Go build (needs git and go)

Options:
  --go, --build       Build from source with Go (clones the repo when not run from a checkout).
  --release           Only install the prebuilt GitHub Release (no Go, no git): the binary plus
                      fenpod-runtime-<version>.tar.gz (guest assets + Windows agent), both
                      verified against SHA256SUMS.
  --from-dir DIR      Install DIR/fenpod-<os>-<arch> (output of ./scripts/release-edition.sh
                      community or ./scripts/release-fenpod-host.sh, i.e. dist/fenpod-host).
                      For Pro binaries use ./packaging/install-pro.sh instead.
  --bin-dir DIR       Install directory (default ~/.local/bin; same as FENPOD_GO_BIN=DIR/fenpod).
  --skip-host-tools   Do not run fenpod setup-host --install (CI / offline).
  --with-host-tools   No-op (host tools are installed by default).
  --dry-run           Print what would be installed; host-tools step only prints the
                      package-manager command. Nothing is written.
  -h, --help          Show this help.

Environment:
  FENPOD_GO_BIN=...             Install path of the binary (default ~/.local/bin/fenpod)
  FENPOD_RELEASE_TAG=latest     Release tag for --release / default download
  FENPOD_INSTALL_BINARY=0       Never download a release binary (build with Go instead)
  FENPOD_GIT_REF=main           Branch or tag for the remote git clone (Go build fallback)
  FENPOD_HOME=~/.fenpod         Runtime assets go to $FENPOD_HOME/runtime/<version> (+ current)
  FENPOD_RELEASES_BASE_URL=...  Releases base URL (default https://github.com/fenpod/fenpod/releases)
  WITH_HOST_TOOLS=1             Install qemu/xorriso/p7zip when missing (default; 0 = skip)
  NO_COLOR=1                    Disable ANSI colors
  FENPOD_INSTALL_FORCE_COLOR=1  Enable colors even when stdout is not a TTY

Not supported: --python, --pypi, --venv-only (they belonged to a Python host removed
before the first public release; fenpod is a single Go binary).
EOF
}

removed_flag() {
  ui_err "$1 is not supported: the Python host it belonged to was removed."
  ui_info "fenpod is a single Go binary. Use ./install.sh (default), --go, or --release."
  exit 2
}

MODE="auto"          # auto | go | release | dir
FROM_DIR=""
WITH_HOST_TOOLS="${WITH_HOST_TOOLS:-1}"
DRY_RUN=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --go|--build) MODE="go" ;;
    --release) MODE="release" ;;
    --from-dir)
      [[ $# -ge 2 ]] || { ui_err "--from-dir needs a directory"; exit 2; }
      MODE="dir"
      FROM_DIR="$2"
      shift
      ;;
    --from-dir=*) MODE="dir"; FROM_DIR="${1#--from-dir=}" ;;
    --bin-dir)
      [[ $# -ge 2 ]] || { ui_err "--bin-dir needs a directory"; exit 2; }
      FENPOD_GO_BIN="${2%/}/fenpod"
      shift
      ;;
    --bin-dir=*) FENPOD_GO_BIN="${1#--bin-dir=}"; FENPOD_GO_BIN="${FENPOD_GO_BIN%/}/fenpod" ;;
    --python|--pypi|--venv-only) removed_flag "$1" ;;
    --skip-host-tools) WITH_HOST_TOOLS=0 ;;
    --with-host-tools) WITH_HOST_TOOLS=1 ;; # backwards-compatible no-op (default on)
    --dry-run) DRY_RUN=1 ;;
    -h|--help) usage; exit 0 ;;
    *)
      ui_err "Unknown option: $1"
      usage >&2
      exit 2
      ;;
  esac
  shift
done
case "${WITH_HOST_TOOLS}" in
  0|false|no) WITH_HOST_TOOLS=0 ;;
  *) WITH_HOST_TOOLS=1 ;;
esac
if [[ "${FENPOD_HOST_IMPL:-}" == "python" ]]; then
  ui_err "FENPOD_HOST_IMPL=python is no longer supported (Go host only)."
  exit 2
fi

DEST="${FENPOD_GO_BIN:-${HOME}/.local/bin/fenpod}"

ui_banner "Fenpod CLI installer" "Go host binary - macOS & Linux"

resolve_repo_root() {
  local script_path="$1"
  if [[ -n "${script_path}" && -f "${script_path}" ]]; then
    local d
    d="$(cd "$(dirname "${script_path}")" && pwd)"
    if [[ -f "${d}/../packages/fenpod/go.mod" ]]; then
      (cd "${d}/.." && pwd)
      return
    fi
  fi
  printf '%s\n' ""
}

REPO_ROOT="$(resolve_repo_root "${BASH_SOURCE[0]:-}")"
FROM_CHECKOUT=0
[[ -n "${REPO_ROOT}" ]] && FROM_CHECKOUT=1
FENPOD_CLONE_TMP=""
cleanup() {
  if [[ -n "${FENPOD_CLONE_TMP}" ]]; then
    rm -rf "${FENPOD_CLONE_TMP}"
  fi
}
trap cleanup EXIT

detect_goos_goarch() {
  local goos goarch
  goos="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$(uname -m)" in
    arm64|aarch64) goarch="arm64" ;;
    x86_64|amd64) goarch="amd64" ;;
    *) return 1 ;;
  esac
  case "${goos}" in
    darwin|linux) ;;
    *) return 1 ;;
  esac
  # A terminal running under Rosetta reports x86_64 on an Apple Silicon Mac:
  # install the native build there, the Intel build cannot run Windows VMs.
  if [[ "${goos}" == "darwin" && "${goarch}" == "amd64" ]] &&
    [[ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" == "1" ]]; then
    goarch="arm64"
  fi
  printf '%s-%s\n' "${goos}" "${goarch}"
}

# warn_unsupported_host tells Intel Mac users early that VMs will not run there.
warn_unsupported_host() {
  if [[ "$(uname -s)" == "Darwin" && "$(uname -m)" == "x86_64" ]] &&
    [[ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" != "1" ]]; then
    ui_warn "Intel Macs are not supported: Fenpod runs Windows VMs on Apple Silicon Macs and on Linux (x64 or ARM64). The CLI installs, but it cannot create a VM on this Mac."
  fi
}

print_prereq_note() {
  warn_unsupported_host
  ui_blank
  ui_box_begin "What this installer does"
  ui_box_line "Installs: fenpod host CLI (single Go binary) -> ${DEST}"
  if [[ "${WITH_HOST_TOOLS}" -eq 1 ]]; then
    ui_box_line "Also installs when missing: qemu, xorriso, p7zip (fenpod setup-host --install)"
  else
    ui_box_line "Skips host tools (--skip-host-tools); does not install Windows ISO or create a VM"
  fi
  ui_box_end
}

# Install a file atomically to DEST.
place_binary() {
  local src="$1"
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    ui_step "Dry-run: would install ${src} -> ${DEST}"
    return 0
  fi
  mkdir -p "$(dirname "${DEST}")"
  local tmp
  tmp="$(mktemp "$(dirname "${DEST}")/.fenpod-install.XXXXXX")"
  cp "${src}" "${tmp}"
  chmod 755 "${tmp}"
  mv "${tmp}" "${DEST}"
  ui_ok "Installed ${DEST}"
}

sha256_of() {
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    sha256sum "$1" | awk '{print $1}'
  fi
}

# Verify FILE against the line for ASSET in a SHA256SUMS file (when the line exists).
verify_checksum() {
  local file="$1" asset="$2" sums="$3"
  local want got
  want="$(awk -v a="${asset}" '$2 == a || $2 == "*"a {print $1; exit}' "${sums}")"
  if [[ -z "${want}" ]]; then
    ui_warn "SHA256SUMS has no entry for ${asset} - skipping checksum verification"
    return 0
  fi
  got="$(sha256_of "${file}")"
  if [[ "${want}" != "${got}" ]]; then
    ui_err "Checksum mismatch for ${asset} (want ${want}, got ${got})"
    return 1
  fi
  ui_ok "SHA-256 verified (${asset})"
}

FENPOD_HOME_DIR="${FENPOD_HOME:-${HOME}/.fenpod}"
RUNTIME_INSTALLED=""

# What Fenpod downloads and builds at run time (Windows ISOs, the prepared install
# image, driver and package caches) is written under the runtime directory. That
# directory is per version, so without this an upgrade would download everything
# again and leave the old copies behind. Keep the data in $FENPOD_HOME/data and
# link it into each runtime version instead.
#
#   persist_runtime_data RUNTIME_VERSION_DIR [fresh]
#
# Existing folders are moved (never overwritten); what cannot be moved because
# the name is already taken is moved to "$FENPOD_HOME/data/.previous-<version>/<name>"
# (outside the runtime folder, so reinstalling that version cannot delete it). With
# "fresh" (a bundle that was just unpacked: only its own files) such leftovers are dropped.
persist_runtime_data() {
  local dir="$1" fresh="${2:-}" data="${FENPOD_HOME_DIR}/data"
  local pair rel name link target entry
  [[ -d "${dir}" ]] || return 0
  for pair in "packages/windows-vm/iso-drop:iso-drop" "packages/windows-vm/cache:windows-vm-cache" ".cache:host-cache"; do
    rel="${pair%%:*}"
    name="${pair##*:}"
    link="${dir}/${rel}"
    target="${data}/${name}"
    [[ -L "${link}" ]] && continue
    mkdir -p "${target}" "$(dirname "${link}")"
    if [[ -d "${link}" ]]; then
      for entry in "${link}"/* "${link}"/.[!.]* "${link}"/..?*; do
        [[ -e "${entry}" || -L "${entry}" ]] || continue
        [[ -e "${target}/$(basename "${entry}")" ]] && continue
        mv "${entry}" "${target}/"
      done
      if ! rmdir "${link}" 2>/dev/null; then
        if [[ -n "${fresh}" ]]; then
          rm -rf "${link}"
        else
          mkdir -p "${data}/.previous-$(basename "${dir}")"
          rm -rf "${data}/.previous-$(basename "${dir}")/${name}"
          mv "${link}" "${data}/.previous-$(basename "${dir}")/${name}"
        fi
      fi
    fi
    ln -s "${target}" "${link}"
  done
}

# Extract a fenpod-runtime-<version>.tar.gz to $FENPOD_HOME/runtime/<version> and point
# $FENPOD_HOME/runtime/current at it (the binary's harness-root fallback).
install_runtime_bundle() {
  local tarball="$1" version="$2"
  local rt_root="${FENPOD_HOME_DIR}/runtime"
  local dest="${rt_root}/${version}"
  ui_section "Runtime assets"
  ui_kv "Bundle" "$(basename "${tarball}")"
  ui_kv "Output" "${dest}"
  mkdir -p "${rt_root}"
  local stage
  stage="$(mktemp -d "${rt_root}/.extract.XXXXXX")"
  if ! tar -xzf "${tarball}" -C "${stage}"; then
    rm -rf "${stage}"
    ui_err "Could not extract ${tarball}"
    exit 1
  fi
  if [[ ! -f "${stage}/fenpod-runtime-${version}/packages/windows-vm/image-manifest.json" ]]; then
    rm -rf "${stage}"
    ui_err "Runtime bundle is missing packages/windows-vm/image-manifest.json"
    exit 1
  fi
  # Rescue downloads and caches of every installed version first: a version from
  # before this change kept them inside its own folder. The first rescued file of a
  # name wins, so start with the version "current" points to, then newest first.
  local other cur=""
  [[ -L "${rt_root}/current" ]] && cur="$(readlink "${rt_root}/current")"
  cur="${cur%/}"
  cur="${cur##*/}"
  for other in $( {
    [[ -n "${cur}" && -d "${rt_root}/${cur}" ]] && echo "${cur}"
    for other in "${rt_root}"/*/; do
      other="${other%/}"
      [[ -d "${other}" && ! -L "${other}" ]] || continue
      other="${other##*/}"
      [[ "${other}" == "${cur}" ]] || echo "${other}"
    done | sort -t. -k1,1nr -k2,2nr -k3,3nr
  } ); do
    persist_runtime_data "${rt_root}/${other}"
  done
  rm -rf "${dest}"
  mv "${stage}/fenpod-runtime-${version}" "${dest}"
  rm -rf "${stage}"
  persist_runtime_data "${dest}" fresh
  ln -sfn "${version}" "${rt_root}/current.tmp"
  mv -Tf "${rt_root}/current.tmp" "${rt_root}/current" 2>/dev/null \
    || { rm -f "${rt_root}/current"; mv "${rt_root}/current.tmp" "${rt_root}/current"; }
  RUNTIME_INSTALLED="${dest}"
  ui_ok "Runtime ${version} -> ${rt_root}/current"
  ui_kv "Downloads and caches" "${FENPOD_HOME_DIR}/data (kept across upgrades)"
}

# Download the Community release (binary + runtime bundle). Returns 1 when no asset is available.
install_release_binary() {
  if ! command -v curl >/dev/null 2>&1; then
    ui_info "curl not found - cannot download a release binary"
    return 1
  fi
  local plat asset tag base url tmpdir runtime_asset="" runtime_version=""
  if ! plat="$(detect_goos_goarch)"; then
    ui_info "No release binary for $(uname -s)/$(uname -m)"
    return 1
  fi
  asset="fenpod-${plat}"
  tag="${FENPOD_RELEASE_TAG:-latest}"
  if [[ "${tag}" == "latest" ]]; then
    base="${RELEASES_BASE_URL}/latest/download"
  else
    base="${RELEASES_BASE_URL}/download/${tag}"
  fi
  url="${base}/${asset}"
  ui_section "Community release"
  ui_kv "URL" "${url}"
  ui_kv "Output" "${DEST}"
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    ui_step "Dry-run: would download ${url} + fenpod-runtime-<version>.tar.gz + SHA256SUMS"
    ui_step "Dry-run: would install ${DEST} and ${FENPOD_HOME_DIR}/runtime/<version> (current)"
    return 0
  fi
  tmpdir="$(mktemp -d "${TMPDIR:-/tmp}/fenpod-release.XXXXXX")"
  if ! curl -fsSL "${url}" -o "${tmpdir}/${asset}"; then
    ui_info "No GitHub Release asset ${asset} (tag: ${tag})"
    rm -rf "${tmpdir}"
    return 1
  fi
  if curl -fsSL "${base}/SHA256SUMS" -o "${tmpdir}/SHA256SUMS" 2>/dev/null; then
    if ! verify_checksum "${tmpdir}/${asset}" "${asset}" "${tmpdir}/SHA256SUMS"; then
      rm -rf "${tmpdir}"
      exit 1
    fi
    # The single SHA256SUMS names the runtime bundle, so "latest" needs no version lookup.
    runtime_asset="$(awk '{n=$2; sub(/^\*/, "", n); if (n ~ /^fenpod-runtime-.*\.tar\.gz$/) {print n; exit}}' "${tmpdir}/SHA256SUMS")"
  else
    ui_warn "No SHA256SUMS published for ${tag} - skipping checksum verification"
  fi
  if [[ -n "${runtime_asset}" ]]; then
    runtime_version="${runtime_asset#fenpod-runtime-}"
    runtime_version="${runtime_version%.tar.gz}"
    ui_step "Downloading ${runtime_asset}"
    if ! curl -fsSL "${base}/${runtime_asset}" -o "${tmpdir}/${runtime_asset}"; then
      ui_err "Release lists ${runtime_asset} in SHA256SUMS but the download failed"
      rm -rf "${tmpdir}"
      exit 1
    fi
    if ! verify_checksum "${tmpdir}/${runtime_asset}" "${runtime_asset}" "${tmpdir}/SHA256SUMS"; then
      rm -rf "${tmpdir}"
      exit 1
    fi
  else
    ui_warn "Release ${tag} has no runtime bundle - guest assets need a checkout (FENPOD_HARNESS_ROOT)"
  fi
  place_binary "${tmpdir}/${asset}"
  if [[ -n "${runtime_asset}" ]]; then
    install_runtime_bundle "${tmpdir}/${runtime_asset}" "${runtime_version}"
  fi
  rm -rf "${tmpdir}"
  return 0
}

install_from_dir() {
  local plat cand
  if ! plat="$(detect_goos_goarch)"; then
    ui_err "Unsupported platform $(uname -s)/$(uname -m)"
    exit 1
  fi
  cand="${FROM_DIR%/}/fenpod-${plat}"
  ui_section "Local release binary"
  ui_kv "Source" "${cand}"
  ui_kv "Output" "${DEST}"
  if [[ ! -f "${cand}" ]]; then
    if [[ -f "${FROM_DIR%/}/fenpod-pro-${plat}" ]]; then
      ui_err "Only a Pro binary found in ${FROM_DIR} - use ./packaging/install-pro.sh --from-dir ${FROM_DIR}"
    else
      ui_err "Missing ${cand} (build with ./scripts/release-edition.sh community)"
    fi
    exit 1
  fi
  if [[ -f "${FROM_DIR%/}/SHA256SUMS" ]]; then
    verify_checksum "${cand}" "fenpod-${plat}" "${FROM_DIR%/}/SHA256SUMS" || exit 1
  fi
  place_binary "${cand}"
}

ensure_source_checkout() {
  if [[ -n "${REPO_ROOT}" ]]; then
    return 0
  fi
  command -v git >/dev/null 2>&1 || {
    ui_err "git is required to build from source without a checkout."
    ui_info "Install git, clone ${UPSTREAM_GIT_URL}, or use --release."
    exit 1
  }
  local ref="${FENPOD_GIT_REF:-main}"
  ui_section "Fetch source"
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    ui_step "Dry-run: would clone ${UPSTREAM_GIT_URL} (ref: ${ref}) to a temp dir"
    REPO_ROOT="<temp clone>"
    return 0
  fi
  FENPOD_CLONE_TMP="$(mktemp -d "${TMPDIR:-/tmp}/fenpod-install.XXXXXX")"
  ui_step "Cloning ${UPSTREAM_GIT_URL} (ref: ${ref})"
  if ! git clone --depth 1 --branch "${ref}" "${UPSTREAM_GIT_URL}" "${FENPOD_CLONE_TMP}/fenpod"; then
    ui_err "git clone failed (wrong FENPOD_GIT_REF?)."
    exit 1
  fi
  ui_ok "Repository cloned"
  REPO_ROOT="${FENPOD_CLONE_TMP}/fenpod"
  source_ui_lib "${REPO_ROOT}" || true
}

install_go_build() {
  if ! command -v go >/dev/null 2>&1; then
    ui_err "Go toolchain not found - install Go (see packages/fenpod/go.mod) or use --release."
    exit 1
  fi
  ensure_source_checkout
  ui_section "Go host CLI (build from source)"
  ui_kv "Source" "${REPO_ROOT}"
  ui_kv "Output" "${DEST}"
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    ui_step "Dry-run: would run FENPOD_GO_BIN=${DEST} ${REPO_ROOT}/scripts/build-fenpod.sh"
    return 0
  fi
  mkdir -p "$(dirname "${DEST}")"
  FENPOD_GO_BIN="${DEST}" "${REPO_ROOT}/scripts/build-fenpod.sh"
}

maybe_install_host_tools() {
  if [[ "${WITH_HOST_TOOLS}" -ne 1 ]]; then
    ui_info "Host tools skipped - later: fenpod setup-host --install"
    return 0
  fi
  ui_section "Host VM tools"
  local wb="${DEST}"
  if [[ ! -x "${wb}" ]]; then
    if [[ "${DRY_RUN}" -eq 1 ]]; then
      ui_step "Dry-run: would run ${wb} setup-host --install --format text"
      return 0
    fi
    ui_err "fenpod not found at ${wb} after CLI install - cannot run setup-host --install"
    exit 1
  fi
  local args=(setup-host --install --format text)
  if [[ "${DRY_RUN}" -eq 1 ]]; then
    args+=(--dry-run)
    ui_step "Dry-run: ${wb} ${args[*]}"
  else
    ui_step "Running: ${wb} ${args[*]}"
  fi
  if ! "${wb}" "${args[@]}"; then
    ui_err "setup-host --install failed - fix host packages, then: fenpod setup-host --install"
    exit 1
  fi
  ui_ok "Host tools step finished"
}

ui_section "Environment"
if [[ "${FROM_CHECKOUT}" -eq 1 ]]; then
  ui_kv "Checkout" "${REPO_ROOT}"
else
  ui_kv "Checkout" "(none - remote install)"
fi
ui_kv "Go" "$(command -v go 2>/dev/null || echo 'not found')"
print_prereq_note

case "${MODE}" in
  go) install_go_build ;;
  release)
    if ! install_release_binary; then
      ui_err "No release binary available - build from source with --go (needs Go)."
      exit 1
    fi
    ;;
  dir) install_from_dir ;;
  auto)
    if [[ "${FROM_CHECKOUT}" -eq 1 ]] && command -v go >/dev/null 2>&1; then
      ui_info "Checkout + go on PATH: building from source (pass --release for the prebuilt binary)."
      install_go_build
    elif [[ "${FENPOD_INSTALL_BINARY:-1}" != "0" ]] && install_release_binary; then
      :
    elif command -v go >/dev/null 2>&1; then
      ui_info "Falling back to a Go build from source."
      install_go_build
    else
      ui_err "No release binary could be installed and Go is not on PATH."
      ui_info "Install Go and re-run, or download fenpod-<os>-<arch> from ${RELEASES_BASE_URL}."
      exit 1
    fi
    ;;
esac

maybe_install_host_tools

if [[ "${DRY_RUN}" -eq 1 ]]; then
  ui_done "Dry-run complete (nothing written)"
  exit 0
fi

next_steps=("Ensure $(dirname "${DEST}") is on PATH" "fenpod version --format json")
if [[ -n "${RUNTIME_INSTALLED}" ]]; then
  : # self-contained release install: guest assets in ${FENPOD_HOME_DIR}/runtime/current
elif [[ "${FROM_CHECKOUT}" -eq 1 ]]; then
  next_steps+=("Outside the checkout: export FENPOD_HARNESS_ROOT=${REPO_ROOT}")
else
  next_steps+=("Clone ${UPSTREAM_GIT_URL} for guest assets, then export FENPOD_HARNESS_ROOT=<clone>")
fi
next_steps+=("fenpod setup-host" "fenpod doctor")
ui_done "fenpod installed"
ui_next_steps "${next_steps[@]}"
