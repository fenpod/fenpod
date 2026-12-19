#!/usr/bin/env bash
# Check that speed-check.sh refuses empty option values and names the project and
# VM on every fenpod call (a fake fenpod records the calls; no VM is started).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/fenpod-speed-args.XXXXXX")"
trap 'rm -rf "${WORK}"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

iso="${WORK}/win.iso"; : > "${iso}"
fake="${WORK}/fenpod"
cat > "${fake}" <<FAKE
#!/bin/sh
echo "\$*" >> "${WORK}/calls"
case "\$1" in stop-vm) echo '{"clean_shutdown": true, "message": "ok"}' ;; esac
exit 0
FAKE
chmod +x "${fake}"

for bad in '--vm-name|' '--vm-name|  ' '--vm-name' '--project|' '--runs|' '--vm-name|--keep'; do
  IFS='|' read -r opt val <<<"${bad}"
  args=(--windows-iso "${iso}" "${opt}")
  [[ "${bad}" == *"|"* ]] && args+=("${val}")
  rm -f "${WORK}/calls"
  if FENPOD="${fake}" TMPDIR="${WORK}" bash "${REPO_ROOT}/scripts/speed-check.sh" "${args[@]}" >/dev/null 2>&1; then
    fail "accepted ${bad}"
  fi
  [[ ! -e "${WORK}/calls" ]] || fail "${bad}: fenpod was called"
done

rm -f "${WORK}/calls"
FENPOD="${fake}" TMPDIR="${WORK}" bash "${REPO_ROOT}/scripts/speed-check.sh" \
  --windows-iso "${iso}" --project /p --vm-name vm1 --runs 1 >/dev/null 2>&1 || fail "valid run failed"
for cmd in "project up" stop-vm destroy-vm; do
  grep -q "^${cmd} --project /p --vm-name vm1" "${WORK}/calls" || fail "${cmd} not called with --project /p --vm-name vm1: $(cat "${WORK}/calls")"
done
echo "ok: speed-check option checks"
