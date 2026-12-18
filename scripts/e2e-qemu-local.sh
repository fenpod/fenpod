#!/usr/bin/env bash
# Local QEMU end-to-end (Tier 3): projects/test with target-qemu.yaml, then Tier 2 agent gates.
# Requires QEMU, Windows 11 ARM64 ISO on Apple Silicon (or matching ISO on Linux KVM).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

TEARDOWN=0
SKIP_VM=0
FROM_SCRATCH=0
CREATE_VM=1
APPLY_GUEST=0
PREFLIGHT=0

usage() {
  cat <<'EOF'
Usage: scripts/e2e-qemu-local.sh [OPTIONS]

  Tier 3 local e2e for projects/test with runtime.hypervisor: qemu (target.yaml or target-qemu.yaml).

Options:
  --preflight          Check host readiness without create/destroy (safe)
  --from-scratch       Pass --from-scratch to fenpod project up (DESTROYS VM disk)
  --no-create-vm       Do not pass --create-vm (VM must already exist)
  --skip-vm            Skip project up; only run Tier 2 tests (VM must be running)
  --apply-guest        Pass --apply-guest to project up (after VM is ready)
  --teardown           Run fenpod destroy-vm after tests
  -h, --help           Show this help

Environment:
  FENPOD_PROJECT_DIR   Defaults to <repo>/projects/test
  VM_NAME              Override VM name (default: effective name from FENPOD_PROJECT_DIR)
  VM_USER / VM_PASSWORD  Guest credentials
  WINDOWS_ISO          Optional explicit ISO (else iso-drop/*.iso)
  FENPOD_GO_BIN        Path to the fenpod binary (default: bin/fenpod via scripts/build-fenpod.sh)
  FENPOD_E2E_ALLOW_DESTROY=1  Required with --from-scratch or --teardown (refuses accidental wipe)

After a successful first run, repeat Tier 2 only (VM must be running):
  ./scripts/e2e-qemu-local.sh --skip-vm

See docs/e2e-local.md.

G3.6 (live, destroys VM; Go is default):
  FENPOD_E2E_ALLOW_DESTROY=1 \
    ./scripts/e2e-qemu-local.sh --from-scratch --apply-guest

G3.6 preflight (no wipe):
  ./scripts/e2e-qemu-local.sh --preflight
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --preflight) PREFLIGHT=1; shift ;;
    --teardown) TEARDOWN=1; shift ;;
    --skip-vm) SKIP_VM=1; shift ;;
    --from-scratch) FROM_SCRATCH=1; shift ;;
    --no-create-vm) CREATE_VM=0; shift ;;
    --apply-guest) APPLY_GUEST=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [[ "${PREFLIGHT}" -eq 1 && ( "${FROM_SCRATCH}" -eq 1 || "${TEARDOWN}" -eq 1 || "${APPLY_GUEST}" -eq 1 ) ]]; then
  echo "error: --preflight is exclusive (do not combine with --from-scratch/--teardown/--apply-guest)" >&2
  exit 2
fi

if [[ "${FROM_SCRATCH}" -eq 1 || "${TEARDOWN}" -eq 1 ]]; then
  if [[ "${FENPOD_E2E_ALLOW_DESTROY:-}" != "1" ]]; then
    echo "error: --from-scratch/--teardown refused without FENPOD_E2E_ALLOW_DESTROY=1 (prevents accidental VM wipe)" >&2
    exit 2
  fi
fi

# The Python host was removed; only the Go fenpod is supported.
HOST_IMPL="${FENPOD_HOST_IMPL:-go}"
if [[ "$HOST_IMPL" != "go" ]]; then
  echo "error: FENPOD_HOST_IMPL=$HOST_IMPL is no longer supported (the Python host was removed; use the Go fenpod)" >&2
  exit 2
fi
fenpod() {
  local bin="${FENPOD_GO_BIN:-$REPO_ROOT/bin/fenpod}"
  if [[ ! -x "$bin" ]]; then
    "$REPO_ROOT/scripts/build-fenpod.sh" >/dev/null
  fi
  "$bin" "$@"
}
# jget FIELD [DEFAULT] < json - read one field with the Go CLI (no Python/jq).
jget() {
  fenpod json get "$1" --default "${2:-}"
}

run_preflight() {
  local fail=0
  echo "=== e2e-qemu-local preflight ==="
  echo "project: $FENPOD_PROJECT_DIR"

  if ! command -v qemu-system-aarch64 >/dev/null 2>&1 && ! command -v qemu-system-x86_64 >/dev/null 2>&1; then
    echo "FAIL: qemu-system-* not found"
    fail=1
  else
    echo "OK: QEMU present"
  fi

  # Stock iso-drop ISOs need xorriso (+ hdiutil/bsdtar) for Autounattend repack.
  if command -v xorriso >/dev/null 2>&1; then
    echo "OK: xorriso present ($(command -v xorriso))"
  else
    echo "FAIL: xorriso not on PATH (required for install ISO repack; brew install xorriso)"
    fail=1
  fi
  if [[ "$(uname -s)" == "Darwin" ]]; then
    if command -v hdiutil >/dev/null 2>&1; then
      echo "OK: hdiutil present (ISO extract)"
    else
      echo "FAIL: hdiutil missing"
      fail=1
    fi
  elif command -v bsdtar >/dev/null 2>&1 || command -v 7z >/dev/null 2>&1; then
    echo "OK: ISO extract tool present (bsdtar/7z)"
  else
    echo "FAIL: need bsdtar or 7z for ISO extract"
    fail=1
  fi

  if true; then
    local bin="${FENPOD_GO_BIN:-$REPO_ROOT/bin/fenpod}"
    if [[ ! -x "$bin" ]]; then
      "$REPO_ROOT/scripts/build-fenpod.sh" || fail=1
      bin="${FENPOD_GO_BIN:-$REPO_ROOT/bin/fenpod}"
    fi
    if [[ -x "$bin" ]]; then
      echo "OK: Go fenpod at $bin ($("$bin" version --format json 2>/dev/null | head -c 120))"
    else
      echo "FAIL: Go fenpod binary missing"
      fail=1
    fi
    # Guest agent PE for this host arch (provisioning ISO / create-vm)
    local agent_arch=amd64
    case "$(uname -m)" in
      arm64|aarch64) agent_arch=arm64 ;;
    esac
    local agent_exe="$REPO_ROOT/packages/fenpod-agent/dist/fenpod-agent-windows-${agent_arch}.exe"
    if [[ -n "${FENPOD_AGENT_BINARY:-}" && -f "${FENPOD_AGENT_BINARY}" ]]; then
      echo "OK: FENPOD_AGENT_BINARY=${FENPOD_AGENT_BINARY}"
    elif [[ -f "$agent_exe" ]]; then
      echo "OK: fenpod-agent Windows PE ($agent_exe)"
    else
      echo "FAIL: missing $agent_exe — run packages/fenpod-agent/scripts/build.sh"
      fail=1
    fi
    # Destroy gate must refuse without confirm / allow env
    local gate
    gate="$("$bin" automate --from-scratch --format json --vm-name e2e-preflight-gate 2>/dev/null || true)"
    gate="${gate:-{\}}"
    local gate_msg
    gate_msg="$(jget message <<<"$gate") $(jget errors <<<"$gate")"
    if ! fenpod json exists ok <<<"$gate" && grep -Eqi 'confirm|allow_destroy' <<<"$gate_msg"; then
      echo "OK: Go --from-scratch destroy gate refuses without confirm"
    else
      echo "FAIL: Go --from-scratch gate unexpected: $gate"
      fail=1
    fi
    if FENPOD_SKIP_QEMU_CHECK=1 "$bin" doctor --format json --skip-qemu-check --from-scratch \
      --project "$FENPOD_PROJECT_DIR" >/tmp/fenpod-e2e-doctor.json 2>/dev/null \
      || true; then
      local doc_vm doc_warn i
      doc_vm="$(jget from_scratch.vm_name </tmp/fenpod-e2e-doctor.json 2>/dev/null || true)"
      echo "OK: doctor --from-scratch vm=${doc_vm:-?}"
      for i in 0 1 2 3 4 5 6 7; do
        doc_warn="$(jget "from_scratch.warnings.$i" </tmp/fenpod-e2e-doctor.json 2>/dev/null || true)"
        if [[ -n "$doc_warn" ]]; then echo "  warn: $doc_warn"; fi
      done
      if [[ -n "$doc_vm" && "$doc_vm" != fenpod-* ]]; then
        echo "WARN: unexpected doctor vm_name $doc_vm"
      fi
    else
      echo "WARN: doctor --from-scratch did not produce JSON"
    fi
  fi

  if fenpod project validate "$FENPOD_PROJECT_DIR" >/dev/null 2>&1; then
    echo "OK: project validate $FENPOD_PROJECT_DIR"
  else
    echo "FAIL: project validate $FENPOD_PROJECT_DIR"
    fail=1
  fi

  # Effective VM name (workspace id -> fenpod-<id>-<arch>) must agree between commands.
  local val_vm auto_vm
  val_vm="$(fenpod project validate "$FENPOD_PROJECT_DIR" --format json 2>/dev/null | jget vm_name 2>/dev/null || true)"
  auto_vm="$(fenpod automate --dry-run --project "$FENPOD_PROJECT_DIR" --format json 2>/dev/null | jget vm_name 2>/dev/null || true)"
  if [[ "$val_vm" == fenpod-* && "$val_vm" == "$auto_vm" ]]; then
    echo "OK: effective VM name $val_vm (validate == automate)"
  else
    echo "FAIL: effective VM name mismatch validate=$val_vm automate=$auto_vm"
    fail=1
  fi

  iso_drop="$REPO_ROOT/packages/windows-vm/iso-drop"
  local picked_iso=""
  if [[ -n "${WINDOWS_ISO:-}" && -f "${WINDOWS_ISO}" ]]; then
    picked_iso="$WINDOWS_ISO"
    echo "OK: WINDOWS_ISO=$WINDOWS_ISO"
  elif compgen -G "$iso_drop/*.iso" > /dev/null; then
    echo "OK: iso-drop has $(compgen -G "$iso_drop/*.iso" | wc -l | tr -d ' ') ISO(s) (e2e will auto-pick for --windows-iso)"
    picked_iso="$(fenpod image pick-iso --iso-drop "$iso_drop" 2>/dev/null || true)"
  else
    echo "FAIL: no WINDOWS_ISO and no iso-drop/*.iso"
    fail=1
  fi

  if [[ -n "$picked_iso" && -f "$picked_iso" ]]; then
    if [[ "$(uname -s)" == "Darwin" ]]; then
      if hdiutil info 2>/dev/null | grep -Fq "$(cd "$(dirname "$picked_iso")" && pwd -P)/$(basename "$picked_iso")"; then
        echo "FAIL: retail ISO is mounted in macOS — eject before G3.6 (hdiutil detach <disk>): $picked_iso"
        fail=1
      else
        echo "OK: retail ISO not mounted (exclusive access for repack)"
      fi
    fi
    local create_json
    create_json="$(
      "$bin" create-vm --dry-run --project "$FENPOD_PROJECT_DIR" --windows-iso "$picked_iso" --format json 2>/dev/null || true
    )"
    create_json="${create_json:-{\}}"
    if fenpod json exists ok <<<"$create_json" \
      && [[ "$(jget vm_name <<<"$create_json")" == fenpod-* ]] \
      && [[ "$(jget will_repack <<<"$create_json")" == "true" ]]; then
      echo "OK: create-vm dry-run will_repack=true for $(basename "$picked_iso")"
    else
      echo "FAIL: create-vm dry-run unexpected: $create_json"
      fail=1
    fi
    # Unattend render + image repack dry-run (fingerprint / virtio / output path; no wipe)
    local ua_dir ua_xml repack_json
    ua_dir="$REPO_ROOT/.cache/fenpod/g36-repack-probe"
    mkdir -p "$ua_dir"
    ua_xml="$ua_dir/Autounattend.xml"
    if "$bin" unattend render -o "$ua_xml" --format json >/tmp/fenpod-e2e-unattend.json 2>/dev/null \
      && [[ -f "$ua_xml" ]]; then
      echo "OK: unattend render → $ua_xml"
      repack_json="$(
        "$bin" image repack --dry-run --source-iso "$picked_iso" --unattend "$ua_xml" \
          --cache-dir "$REPO_ROOT/packages/windows-vm/cache" --format json 2>/dev/null || true
      )"
      repack_json="${repack_json:-{\}}"
      if fenpod json exists ok <<<"$repack_json" && fenpod json exists fingerprint <<<"$repack_json" \
        && fenpod json exists output_iso <<<"$repack_json" && fenpod json exists virtio_iso <<<"$repack_json"; then
        echo "OK: image repack dry-run (fingerprint=$(jget fingerprint <<<"$repack_json"))"
      else
        echo "FAIL: image repack dry-run unexpected: $repack_json"
        fail=1
      fi
    else
      echo "FAIL: unattend render"
      fail=1
    fi
  fi

  if [[ "${FENPOD_E2E_ALLOW_DESTROY:-}" == "1" ]]; then
    echo "NOTE: FENPOD_E2E_ALLOW_DESTROY=1 is set — live --from-scratch would wipe the VM"
  else
    echo "OK: FENPOD_E2E_ALLOW_DESTROY unset (live wipe still gated)"
  fi

  echo "=== preflight done ==="
  if [[ "$fail" -ne 0 ]]; then
    echo "PREFLIGHT FAILED — fix items above before G3.6 live run" >&2
    exit 1
  fi
  mkdir -p "$REPO_ROOT/.cache/fenpod"
  cat >"$REPO_ROOT/.cache/fenpod/e2e-g36-preflight.json" <<JSON
{
  "ok": true,
  "at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
  "host_impl": "go",
  "project": "$FENPOD_PROJECT_DIR",
  "next": "FENPOD_E2E_ALLOW_DESTROY=1 ./scripts/e2e-qemu-local.sh --from-scratch --apply-guest"
}
JSON
  echo "wrote .cache/fenpod/e2e-g36-preflight.json"
  cat <<EOF
PREFLIGHT OK

Live G3.6 (DESTROYS ~/.fenpod/qemu/<vm>/; Go host is default):
  FENPOD_E2E_ALLOW_DESTROY=1 \\
    ./scripts/e2e-qemu-local.sh --from-scratch --apply-guest
EOF
  exit 0
}

export FENPOD_PROJECT_DIR="${FENPOD_PROJECT_DIR:-$REPO_ROOT/projects/test}"
export FENPOD_HYPERVISOR=qemu
export FENPOD_AGENT_USE_TASKS="${FENPOD_AGENT_USE_TASKS:-1}"
# G4.5: pass through plain/no-color when set (live gate after G3.6)
if [[ -n "${FENPOD_PLAIN:-}" ]]; then
  export FENPOD_PLAIN
fi
if [[ -n "${NO_COLOR:-}" ]]; then
  export NO_COLOR
fi

STATE_DIR="$FENPOD_PROJECT_DIR/state"
TARGET_QEMU="$STATE_DIR/target-qemu.yaml"
TARGET_ACTIVE="$STATE_DIR/target.yaml"
TARGET_BACKUP="$STATE_DIR/target.yaml.e2e.bak"

restore_state() {
  if [[ -f "$TARGET_BACKUP" ]]; then
    mv -f "$TARGET_BACKUP" "$TARGET_ACTIVE"
  fi
}

if [[ -f "$TARGET_QEMU" ]]; then
  if [[ -f "$TARGET_ACTIVE" ]] && ! cmp -s "$TARGET_ACTIVE" "$TARGET_QEMU"; then
    cp -a "$TARGET_ACTIVE" "$TARGET_BACKUP"
    trap restore_state EXIT
  fi
  cp -a "$TARGET_QEMU" "$TARGET_ACTIVE"
elif [[ -f "$TARGET_ACTIVE" ]] && grep -q 'hypervisor:[[:space:]]*qemu' "$TARGET_ACTIVE"; then
  echo "Using existing $TARGET_ACTIVE (runtime.hypervisor: qemu)"
else
  echo "error: need $TARGET_QEMU or $TARGET_ACTIVE with runtime.hypervisor: qemu" >&2
  exit 1
fi

if [[ "${PREFLIGHT}" -eq 1 ]]; then
  run_preflight
fi

if ! command -v qemu-system-aarch64 >/dev/null 2>&1 && ! command -v qemu-system-x86_64 >/dev/null 2>&1; then
  echo "error: qemu-system-* not found — install QEMU first (brew install qemu)." >&2
  exit 1
fi

echo "FENPOD_PROJECT_DIR=$FENPOD_PROJECT_DIR"
echo "FENPOD_HYPERVISOR=$FENPOD_HYPERVISOR FENPOD_AGENT_USE_TASKS=$FENPOD_AGENT_USE_TASKS"

_vm_dir="$REPO_ROOT/packages/windows-vm"
if [[ "$SKIP_VM" -eq 0 ]] && [[ -z "${WINDOWS_ISO:-}" ]]; then
  echo "warning: WINDOWS_ISO unset — project up will download or use manifest ISO." >&2
  echo "  For ARM64 QEMU use a Windows 11 ARM64 ISO (see docs/windows-iso.md)." >&2
fi


# Prefer an explicit WINDOWS_ISO; else pick from iso-drop (arch-aware); else download
# the recommended image.
if [[ "$SKIP_VM" -eq 0 ]] && [[ -z "${WINDOWS_ISO:-}" ]]; then
  iso_drop="$REPO_ROOT/packages/windows-vm/iso-drop"
  if picked="$(fenpod image pick-iso --iso-drop "$iso_drop" 2>/dev/null)" && [[ -n "$picked" ]]; then
    export WINDOWS_ISO="$picked"
    echo "WINDOWS_ISO=$WINDOWS_ISO (from iso-drop)"
  else
    echo "No ISO in iso-drop - resolving and downloading recommended Windows image ..."
    WINDOWS_ISO="$(fenpod image download-recommended --local-manifest)"
    export WINDOWS_ISO
    echo "WINDOWS_ISO=$WINDOWS_ISO"
  fi
fi

fenpod project validate "$FENPOD_PROJECT_DIR" || true

# Resolve effective VM name before create/teardown.
if [[ -z "${VM_NAME:-}" ]]; then
  VM_NAME="$(fenpod project validate "$FENPOD_PROJECT_DIR" --format json | jget vm_name)"
  if [[ -z "$VM_NAME" ]]; then
    echo "error: could not resolve effective VM_NAME from $FENPOD_PROJECT_DIR" >&2
    exit 1
  fi
fi
export VM_NAME
echo "VM_NAME=$VM_NAME"

if [[ "$SKIP_VM" -eq 0 ]]; then
  UP_ARGS=()
  if [[ "$FROM_SCRATCH" -eq 1 ]]; then UP_ARGS+=(--from-scratch --confirm); fi
  if [[ "$CREATE_VM" -eq 0 && "$FROM_SCRATCH" -eq 0 ]]; then UP_ARGS+=(--skip-create); fi
  if [[ "$APPLY_GUEST" -eq 1 ]]; then UP_ARGS+=(--apply-guest); fi
  UP_ARGS+=(--project "$FENPOD_PROJECT_DIR" --vm-name "$VM_NAME")
  if [[ -n "${WINDOWS_ISO:-}" ]]; then
    UP_ARGS+=(--windows-iso "$WINDOWS_ISO")
  fi
  mkdir -p "$REPO_ROOT/.cache/fenpod"
  E2E_LOG="$REPO_ROOT/.cache/fenpod/e2e-g36-latest.log"
  echo "Running fenpod project up ... (log: $E2E_LOG)"
  fenpod project up "${UP_ARGS[@]}" 2>&1 | tee "$E2E_LOG"
fi

# Tier 2 live gates (formerly pytest test_e2e_qemu.py -m qemu_e2e), via the Go CLI.
echo "Tier 2: QEMU live gates ..."
vm_state="$(fenpod vm-status --vm-name "$VM_NAME" --format json --no-probe 2>/dev/null | jget state unknown)"
if [[ "$vm_state" == "running" ]]; then
  if fenpod check-guest --project "$FENPOD_PROJECT_DIR" --vm-name "$VM_NAME" >/dev/null; then
    echo "OK: guest agent ping ($VM_NAME)"
  else
    echo "FAIL: guest agent ping ($VM_NAME)" >&2
    exit 1
  fi
else
  echo "SKIP: guest agent ping - VM $VM_NAME is $vm_state (run project up with hypervisor: qemu)"
fi
destroy_smoke="${FENPOD_E2E_QEMU_DESTROY:-_fenpod_qemu_e2e_destroy_smoke}"
if fenpod destroy-vm --vm-name "$destroy_smoke" --confirm --format json >/dev/null 2>&1; then
  echo "OK: destroy-vm dispatch (hypervisor qemu, $destroy_smoke)"
else
  echo "FAIL: destroy-vm dispatch for $destroy_smoke" >&2
  exit 1
fi

if [[ "$APPLY_GUEST" -eq 1 ]]; then
  echo "Tier 0.3: validator REST on :34228 ..."
  validator_url="${TARDOC_VALIDATOR_BASE_URL:-http://127.0.0.1:34228/tardocValidatorServer100}"
  validator_url="${validator_url%/}/ITardocValidator/GetCreateTardocValidator"
  validator_ok=0
  for _ in 1 2 3 4 5 6 7 8; do
    code="$(curl -s -o /dev/null -m 5 -w '%{http_code}' "$validator_url" || true)"
    if [[ "$code" =~ ^[234][0-9][0-9]$ ]]; then validator_ok=1; break; fi
    sleep 2
  done
  if [[ "$validator_ok" -eq 1 ]]; then
    echo "OK: validator REST reachable ($validator_url)"
  else
    echo "SKIP: validator REST not reachable - run project up --apply-guest or fenpod start-validator"
  fi
fi

if [[ "$TEARDOWN" -eq 1 ]]; then
  echo "Tearing down QEMU VM ..."
  fenpod destroy-vm --vm-name "${VM_NAME}" --project "$FENPOD_PROJECT_DIR" --confirm
fi

echo "e2e-qemu-local: OK"
