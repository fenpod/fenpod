#!/usr/bin/env bash
# Idempotent QEMU clean reinstall: purge stale install ISO cache, refresh CLI, project up --from-scratch.
# See docs/qemu.md § "Clean reinstall".
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

PROJECT_DIR="${FENPOD_PROJECT_DIR:-$REPO_ROOT/projects/test}"
PURGE_CACHE=0
RUN_SETUP_HOST=1
APPLY_GUEST=0
DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: scripts/qemu-from-scratch.sh [OPTIONS]

  Destroy the project VM (if present), rebuild the repacked install ISO from repo
  provisioning scripts, run unattended Windows setup, and wait for fenpod-agent.

Options:
  --project PATH       Fenpod project directory (default: projects/test; created if missing)
  --purge-iso-cache    Delete fenpod-*-install-*.iso cache (forces xorriso repack; slower)
  --no-cache-purge     Keep ISO cache (default)
  --skip-setup-host    Skip fenpod setup-host --install
  --apply-guest        Pass --apply-guest to project up (winget/catalog after agent is up)
  --dry-run            Print actions only
  -h, --help           Show this help

Environment (recommended):
  FENPOD_HYPERVISOR=qemu          (set automatically)
  VM_USER / VM_PASSWORD           Guest login (default FenpodVm / FenpodVm!ChangeMe)
  WINDOWS_ISO                     Optional; otherwise iso-drop / image download

Do NOT set (unless experimenting):
  FENPOD_QEMU_ENABLE_VIRTIO_GPU=1   (breaks Win11 ARM display; use RDP :3389)

After success:
  fenpod check-guest --project <project>
  RDP: 127.0.0.1:3389  (same credentials as VM_USER/VM_PASSWORD)
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --project) PROJECT_DIR="$2"; shift 2 ;;
    --purge-iso-cache) PURGE_CACHE=1; shift ;;
    --no-cache-purge) PURGE_CACHE=0; shift ;;
    --skip-setup-host) RUN_SETUP_HOST=0; shift ;;
    --apply-guest) APPLY_GUEST=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

export FENPOD_PROJECT_DIR="$PROJECT_DIR"
export FENPOD_HYPERVISOR=qemu
export FENPOD_AGENT_USE_TASKS=1
unset FENPOD_QEMU_ENABLE_VIRTIO_GPU || true

FENPOD="$REPO_ROOT/scripts/fenpod"

CACHE_DIR="$REPO_ROOT/packages/windows-vm/cache"

run() {
  if [[ "$DRY_RUN" -eq 1 ]]; then
    echo "[dry-run] $*"
  else
    "$@"
  fi
}

echo "==> Fenpod QEMU clean reinstall"
echo "    project: $PROJECT_DIR"
echo "    fenpod:  $FENPOD"

ensure_project_dir() {
  if [[ -f "$PROJECT_DIR/fenpod.toml" ]]; then
    return 0
  fi
  echo "==> No fenpod.toml at $PROJECT_DIR — scaffolding project (init + state)"
  run mkdir -p "$PROJECT_DIR"
  if [[ -f "$REPO_ROOT/projects/test/fenpod.toml" && "$PROJECT_DIR" != "$REPO_ROOT/projects/test" ]]; then
    echo "    (copying template from projects/test/)"
    run mkdir -p "$PROJECT_DIR/state"
    run cp "$REPO_ROOT/projects/test/fenpod.toml" "$PROJECT_DIR/fenpod.toml"
    run cp "$REPO_ROOT/projects/test/state/target.yaml" "$PROJECT_DIR/state/target.yaml"
    return 0
  fi
  run "$FENPOD" project init --force "$PROJECT_DIR"
  run "$FENPOD" --project "$PROJECT_DIR" project state init --force --template dev
  run "$FENPOD" --project "$PROJECT_DIR" project state add win11pro
  run "$FENPOD" --project "$PROJECT_DIR" project state add bundle:windows-app-testing
  run "$FENPOD" --project "$PROJECT_DIR" project state add powershell-7:latest
  run "$FENPOD" --project "$PROJECT_DIR" project state add windows-terminal:latest
}

ensure_project_dir

if [[ "${FENPOD_FROM_SCRATCH_PURGE_ISO:-}" == "1" ]]; then
  PURGE_CACHE=1
fi

if [[ "$PURGE_CACHE" -eq 1 ]]; then
  echo "==> Purging repacked install ISO cache (forces reprovision + catalog plan refresh)"
  run rm -f "$CACHE_DIR"/fenpod-*64-install-*.iso
  run rm -f "$CACHE_DIR"/fenpod-*64-install-*.iso.meta.json
  run rm -f "$CACHE_DIR"/fenpod-*64-install-attended-*.iso
  run rm -f "$CACHE_DIR"/fenpod-*64-install-attended-*.iso.meta.json
  run rm -rf "$CACHE_DIR/provisioning-iso-staging"
fi

if [[ "$RUN_SETUP_HOST" -eq 1 ]]; then
  echo "==> Host prerequisites (QEMU, fenpod-agent, xorriso, …)"
  run "$FENPOD" setup-host --install
fi

UP_ARGS=(--project "$PROJECT_DIR" project up --from-scratch)
if [[ "$APPLY_GUEST" -eq 1 ]]; then
  UP_ARGS+=(--apply-guest)
fi

echo "==> project up --from-scratch (destroy VM if exists, reinstall, wait for guest agent)"
run "$FENPOD" "${UP_ARGS[@]}"

echo ""
echo "==> Done. Verify:"
echo "    $FENPOD check-guest --project $PROJECT_DIR"
echo "    Credentials: VM_USER/VM_PASSWORD or ~/.fenpod/qemu/<vm>/launch-spec.json"
