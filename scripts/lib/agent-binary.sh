# shellcheck shell=bash
# Default fenpod-agent guest binary for this host. Guest arch == host arch (HVF / KVM).
# Source this file, then: fenpod_default_agent_binary "$REPO_ROOT"

fenpod_guest_arch() {
  case "$(uname -m)" in
    arm64|aarch64) echo arm64 ;;
    *) echo amd64 ;;
  esac
}

fenpod_default_agent_binary() {
  echo "$1/packages/fenpod-agent/dist/fenpod-agent-windows-$(fenpod_guest_arch).exe"
}
