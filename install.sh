#!/usr/bin/env bash
# Repo-root installer entrypoint for clones and GitHub source archives.
#
# Canonical implementation: packaging/install.sh
#   ./install.sh
#   curl -fsSL https://raw.githubusercontent.com/fenpod/fenpod/main/install.sh | bash
#
set -euo pipefail

RAW_INSTALL_URL="${FENPOD_INSTALL_SCRIPT_URL:-https://raw.githubusercontent.com/fenpod/fenpod/main/packaging/install.sh}"

# Checkout / source tarball: packaging/install.sh sits next to this file.
if [[ -n "${BASH_SOURCE[0]:-}" && -f "${BASH_SOURCE[0]}" ]]; then
  here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  if [[ -f "${here}/packaging/install.sh" ]]; then
    exec bash "${here}/packaging/install.sh" "$@"
  fi
fi

# Piped curl|bash (no checkout on disk): fetch the canonical script and run it.
# shellcheck disable=SC2091
exec bash -c "$(curl -fsSL "${RAW_INSTALL_URL}")" bash "$@"
