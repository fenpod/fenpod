#!/usr/bin/env bash
# Open the guest fenpod-agent debug UI in a host browser, signing in with the
# per-VM token (no manual paste into /ui/login).
#
# Usage:
#   scripts/agent-ui.sh
#   scripts/agent-ui.sh --project projects/my-project
#   scripts/agent-ui.sh --vm-dir ~/.fenpod/qemu/fenpod-my-project-arm64
#   scripts/agent-ui.sh /ui/progress          # optional path under /ui/
#
# Starts a short-lived loopback page that POSTs the token to the agent's
# /ui/login (sets the session cookie), then the browser lands on the UI.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CURL_HELPER="$REPO_ROOT/scripts/agent-curl.sh"

NEXT="/ui/"
PASS_THROUGH=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help)
      sed -n '2,14p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    --vm-dir|--vm-name|--project)
      PASS_THROUGH+=("$1" "$2")
      shift 2
      ;;
    /ui|/*)
      NEXT="$1"
      case "$NEXT" in
        /ui|/ui/*) ;;
        *) NEXT="/ui/" ;;
      esac
      shift
      ;;
    *)
      echo "unknown arg: $1" >&2
      exit 2
      ;;
  esac
done

# shellcheck disable=SC1090
eval "$("$CURL_HELPER" ${PASS_THROUGH[@]+"${PASS_THROUGH[@]}"} --print-env)"

if [[ -z "${FENPOD_AGENT_URL:-}" || -z "${FENPOD_AGENT_TOKEN:-}" ]]; then
  echo "error: agent-curl --print-env did not set URL/token" >&2
  exit 1
fi

if ! curl -sS -m 3 -o /dev/null "$FENPOD_AGENT_URL/v1/health" 2>/dev/null; then
  echo "error: agent not reachable at $FENPOD_AGENT_URL (is the VM running?)" >&2
  exit 1
fi

echo "Opening agent UI → ${FENPOD_AGENT_URL}${NEXT}"
echo "  vm: $FENPOD_VM_DIR"

export FENPOD_AGENT_URL FENPOD_AGENT_TOKEN
exec "$REPO_ROOT/scripts/fenpod" guest-agent ui-bridge --next "$NEXT"
