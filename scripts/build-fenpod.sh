#!/usr/bin/env bash
# Build the Go fenpod host CLI into bin/fenpod (Phase 6 distribution path).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${FENPOD_GO_BIN:-$REPO_ROOT/bin/fenpod}"
mkdir -p "$(dirname "$OUT")"

if ! command -v go >/dev/null 2>&1; then
  echo "error: go not found" >&2
  exit 1
fi

# With the Pro overlay present (sync-pro-overlay.sh pull), build the Pro-capable binary:
# Pro workloads (tardoc-validate, sumex-staging, cache mirror ...) need it, and without a
# license it behaves exactly like Community. FENPOD_BUILD_EDITION=community opts out.
TAGS=()
EDITION="community"
if [[ "${FENPOD_BUILD_EDITION:-auto}" != "community" && -f "$REPO_ROOT/packages/fenpod/pro/register/register.go" ]]; then
  TAGS=(-tags fenpod_pro)
  EDITION="pro"
fi

echo "building fenpod ($EDITION) → $OUT"
(cd "$REPO_ROOT/packages/fenpod" && CGO_ENABLED=0 go build -trimpath ${TAGS[@]+"${TAGS[@]}"} -ldflags="-s -w ${FENPOD_PRO_INFO_URL:+-X main.ProInfoURL=$FENPOD_PRO_INFO_URL} ${FENPOD_EXTRA_LDFLAGS:-}" -o "$OUT" ./cmd/fenpod)
echo "ok: $OUT"
"$OUT" version --format json || true
