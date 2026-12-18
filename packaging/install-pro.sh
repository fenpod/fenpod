#!/usr/bin/env bash
# Install a Fenpod Pro host binary over Community fenpod on PATH, then optionally
# activate a license. Customers receive the binary privately; this script only
# places it — it does not download Pro from the public internet.
#
#   ./packaging/install-pro.sh ./fenpod-pro-darwin-arm64
#   ./packaging/install-pro.sh ./fenpod-pro-darwin-arm64 --license ./license.json
#   ./packaging/install-pro.sh --from-dir ./dist/fenpod-host --license ./license.json
#
# Env:
#   FENPOD_GO_BIN   install path (default: ~/.local/bin/fenpod)
#
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  install-pro.sh <fenpod-pro-binary> [--license <license.json>]
  install-pro.sh --from-dir <dir> [--license <license.json>]

Replaces the Community fenpod on PATH with a Pro-capable binary (same command
name). With --license, runs: fenpod license activate <file>

Expired/missing licenses keep Community behaviour until renewed.
EOF
}

DEST="${FENPOD_GO_BIN:-${HOME}/.local/bin/fenpod}"
SRC=""
FROM_DIR=""
LICENSE=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    --from-dir)
      [[ $# -ge 2 ]] || { echo "error: --from-dir needs a directory" >&2; exit 2; }
      FROM_DIR="$2"
      shift 2
      ;;
    --license)
      [[ $# -ge 2 ]] || { echo "error: --license needs a file" >&2; exit 2; }
      LICENSE="$2"
      shift 2
      ;;
    -*)
      echo "error: unknown flag $1" >&2
      usage >&2
      exit 2
      ;;
    *)
      if [[ -n "$SRC" ]]; then
        echo "error: unexpected argument $1" >&2
        exit 2
      fi
      SRC="$1"
      shift
      ;;
  esac
done

detect_goos_goarch() {
  local goos goarch
  goos="$(uname -s | tr '[:upper:]' '[:lower:]')"
  case "$(uname -m)" in
    arm64|aarch64) goarch="arm64" ;;
    x86_64|amd64) goarch="amd64" ;;
    *)
      echo "error: unsupported machine $(uname -m)" >&2
      exit 1
      ;;
  esac
  case "$goos" in
    darwin|linux) ;;
    *)
      echo "error: unsupported OS $goos (want darwin|linux)" >&2
      exit 1
      ;;
  esac
  printf '%s %s\n' "$goos" "$goarch"
}

if [[ -n "$FROM_DIR" ]]; then
  if [[ -n "$SRC" ]]; then
    echo "error: pass either a binary path or --from-dir, not both" >&2
    exit 2
  fi
  read -r goos goarch < <(detect_goos_goarch)
  candidate="${FROM_DIR%/}/fenpod-pro-${goos}-${goarch}"
  if [[ ! -f "$candidate" ]]; then
    echo "error: missing $candidate" >&2
    echo "hint: build with ./scripts/release-edition.sh pro" >&2
    exit 1
  fi
  SRC="$candidate"
fi

if [[ -z "$SRC" ]]; then
  usage >&2
  exit 2
fi
if [[ ! -f "$SRC" ]]; then
  echo "error: binary not found: $SRC" >&2
  exit 1
fi
if [[ -n "$LICENSE" && ! -f "$LICENSE" ]]; then
  echo "error: license not found: $LICENSE" >&2
  exit 1
fi

mkdir -p "$(dirname "$DEST")"
tmp="$(mktemp "${TMPDIR:-/tmp}/fenpod-pro.XXXXXX")"
cleanup() { rm -f "$tmp"; }
trap cleanup EXIT
cp "$SRC" "$tmp"
chmod 755 "$tmp"
# Atomic-ish replace of the Community binary.
mv "$tmp" "$DEST"
trap - EXIT

echo "installed: $DEST"
export PATH="$(dirname "$DEST"):${PATH}"
hash -r 2>/dev/null || true

if [[ -n "$LICENSE" ]]; then
  "$DEST" license activate "$LICENSE"
fi

echo "---"
"$DEST" version --format text || true
ver_json="$("$DEST" version --format json 2>/dev/null || true)"
if [[ -n "$ver_json" ]]; then
  echo "$ver_json"
fi
if ! printf '%s' "$ver_json" | grep -q '"pro_binary": *true'; then
  echo "warning: installed binary does not report pro_binary=true — is this a Pro build?" >&2
  exit 1
fi
if [[ -n "$LICENSE" ]]; then
  if ! printf '%s' "$ver_json" | grep -q '"edition": *"pro"'; then
    echo "note: license may be missing/expired — Pro binary is running as Community until renewed" >&2
  fi
else
  echo "next: fenpod license activate /path/to/license.json"
fi
