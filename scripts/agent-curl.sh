#!/usr/bin/env bash
# Curl the guest fenpod-agent from the host with the per-VM Bearer token injected.
#
# Usage:
#   scripts/agent-curl.sh /v1/ready
#   scripts/agent-curl.sh /v1/info
#   scripts/agent-curl.sh /v1/health          # no auth required, token still sent OK
#   scripts/agent-curl.sh -X POST /v1/reboot -d '{"reason":"manual","delaySeconds":5}'
#   scripts/agent-curl.sh --project projects/my-project /v1/ready
#   scripts/agent-curl.sh --vm-dir ~/.fenpod/qemu/fenpod-my-project-arm64 /v1/ready
#   eval "$(scripts/agent-curl.sh --print-env)"
#   curl -sS -H "$FENPOD_AGENT_AUTH" "$FENPOD_AGENT_URL/v1/ready"
#
# Browser UI (auto sign-in): scripts/agent-ui.sh
#
# Env overrides: FENPOD_VM_DIR, FENPOD_AGENT_TOKEN, FENPOD_AGENT_HOST_PORT, FENPOD_PROJECT_DIR
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
QEMU_HOME="${FENPOD_QEMU_HOME:-$HOME/.fenpod/qemu}"

VM_DIR="${FENPOD_VM_DIR:-}"
VM_NAME=""
PROJECT_DIR="${FENPOD_PROJECT_DIR:-}"
PRINT_ENV=0
PRINT_URL=0
PRINT_TOKEN=0

usage() {
  sed -n '2,16p' "$0" | sed 's/^# \{0,1\}//'
}

host_arch() {
  case "$(uname -m)" in
    arm64|aarch64) echo arm64 ;;
    x86_64|amd64) echo amd64 ;;
    *) uname -m ;;
  esac
}

workspace_id_from_project() {
  local proj="$1" id=""
  [[ -f "$proj/fenpod.toml" ]] || return 1
  id="$(sed -n 's/^[[:space:]]*id[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$proj/fenpod.toml" | head -1)"
  [[ -n "$id" ]] || id="$(basename "$proj")"
  printf '%s\n' "$id"
}

resolve_vm_dir() {
  if [[ -n "$VM_DIR" ]]; then
    printf '%s\n' "$VM_DIR"
    return 0
  fi
  if [[ -n "$VM_NAME" ]]; then
    printf '%s\n' "$QEMU_HOME/$VM_NAME"
    return 0
  fi
  if [[ -n "$PROJECT_DIR" ]]; then
    local abs id
    abs="$(cd "$PROJECT_DIR" 2>/dev/null && pwd)" || abs="$PROJECT_DIR"
    id="$(workspace_id_from_project "$abs" || true)"
    if [[ -n "$id" ]]; then
      printf '%s\n' "$QEMU_HOME/fenpod-${id}-$(host_arch)"
      return 0
    fi
  fi
  # Autodiscover: use the single VM that has an agent token.
  local matches=()
  local d
  for d in "$QEMU_HOME"/fenpod-*/; do
    [[ -f "${d}.fenpod/agent-token.txt" ]] || continue
    matches+=("${d%/}")
  done
  if [[ ${#matches[@]} -eq 1 ]]; then
    printf '%s\n' "${matches[0]}"
    return 0
  fi
  if [[ ${#matches[@]} -gt 1 ]]; then
    echo "error: multiple VMs with agent tokens; pass --vm-dir, --vm-name, or --project" >&2
    printf '  %s\n' "${matches[@]}" >&2
    return 1
  fi
  echo "error: no VM agent token found under $QEMU_HOME" >&2
  echo "  create/start a VM first, or set FENPOD_VM_DIR / --vm-dir" >&2
  return 1
}

agent_port_from_spec() {
  local vm="$1" port="${FENPOD_AGENT_HOST_PORT:-18080}"
  local spec="$vm/launch-spec.json" got="" name
  if [[ -f "$spec" ]]; then
    for name in fenpod-agent agent; do
      got="$("$REPO_ROOT/scripts/fenpod" json get "nat_rules.name=$name.host_port" <"$spec" 2>/dev/null)" || got=""
      [[ "$got" =~ ^[1-9][0-9]*$ ]] && break
      got=""
    done
    [[ -n "$got" ]] && port="$got"
  fi
  printf '%s\n' "$port"
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    -h|--help) usage; exit 0 ;;
    --vm-dir) VM_DIR="$2"; shift 2 ;;
    --vm-name) VM_NAME="$2"; shift 2 ;;
    --project) PROJECT_DIR="$2"; shift 2 ;;
    --print-env) PRINT_ENV=1; shift ;;
    --print-url) PRINT_URL=1; shift ;;
    --print-token) PRINT_TOKEN=1; shift ;;
    --) shift; break ;;
    *) break ;;
  esac
done

VM_DIR="$(resolve_vm_dir)"
TOKEN_FILE="$VM_DIR/.fenpod/agent-token.txt"
if [[ -z "${FENPOD_AGENT_TOKEN:-}" ]]; then
  if [[ ! -f "$TOKEN_FILE" ]]; then
    echo "error: missing agent token: $TOKEN_FILE" >&2
    exit 1
  fi
  FENPOD_AGENT_TOKEN="$(tr -d '[:space:]' <"$TOKEN_FILE")"
fi
if [[ -z "$FENPOD_AGENT_TOKEN" ]]; then
  echo "error: empty agent token ($TOKEN_FILE)" >&2
  exit 1
fi

PORT="$(agent_port_from_spec "$VM_DIR")"
BASE="http://127.0.0.1:${PORT}"
AUTH_HEADER="Authorization: Bearer ${FENPOD_AGENT_TOKEN}"

if [[ "$PRINT_ENV" -eq 1 ]]; then
  # Safe for eval: token is single-line; quote carefully.
  printf "export FENPOD_AGENT_URL=%q\n" "$BASE"
  printf "export FENPOD_AGENT_TOKEN=%q\n" "$FENPOD_AGENT_TOKEN"
  printf "export FENPOD_AGENT_AUTH=%q\n" "$AUTH_HEADER"
  printf "export FENPOD_VM_DIR=%q\n" "$VM_DIR"
  cat <<'EOF'
agent_curl() {
  local path="${1:?path}"; shift || true
  case "$path" in
    /*) path="${FENPOD_AGENT_URL}${path}" ;;
  esac
  curl -sS -H "$FENPOD_AGENT_AUTH" "$path" "$@"
}
EOF
  exit 0
fi

if [[ "$PRINT_URL" -eq 1 ]]; then
  printf '%s\n' "$BASE"
  exit 0
fi
if [[ "$PRINT_TOKEN" -eq 1 ]]; then
  printf '%s\n' "$FENPOD_AGENT_TOKEN"
  exit 0
fi

if [[ $# -eq 0 ]]; then
  usage >&2
  echo "error: pass a path (e.g. /v1/ready) or curl args" >&2
  exit 2
fi

# Allow optional HTTP method as first arg.
CURL_ARGS=()
case "$1" in
  GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)
    CURL_ARGS+=(-X "$1")
    shift
    ;;
esac

TARGET=""
if [[ $# -gt 0 ]]; then
  case "$1" in
    /*)
      TARGET="${BASE}$1"
      shift
      ;;
    http://*|https://*)
      TARGET="$1"
      shift
      ;;
  esac
fi

# Remaining args may include -X/-d/etc. and optionally a path if TARGET unset.
if [[ -z "$TARGET" ]]; then
  # Look for a path-looking arg among leftovers; otherwise require explicit URL.
  for a in "$@"; do
    case "$a" in
      /*) TARGET="${BASE}$a"; break ;;
      http://*|https://*) TARGET="$a"; break ;;
    esac
  done
fi

if [[ -z "$TARGET" ]]; then
  echo "error: no path/URL (example: $0 /v1/ready)" >&2
  exit 2
fi

# Drop a duplicate path arg if we already expanded it into TARGET.
FILTERED=()
for a in "$@"; do
  if [[ "$a" == "${TARGET#"$BASE"}" && "$TARGET" == "$BASE"* ]]; then
    continue
  fi
  if [[ "$a" == "$TARGET" ]]; then
    continue
  fi
  FILTERED+=("$a")
done

exec curl -sS -H "$AUTH_HEADER" ${CURL_ARGS[@]+"${CURL_ARGS[@]}"} "$TARGET" ${FILTERED[@]+"${FILTERED[@]}"}
