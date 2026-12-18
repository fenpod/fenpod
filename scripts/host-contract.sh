#!/usr/bin/env bash
# Go host CLI output contracts (offline): JSON shapes, defaults, help listing,
# destroy gates and phase-6 artifacts. Replaces the former Python-vs-Go host-parity.sh.
#
#   ./scripts/host-contract.sh [--phase 6]
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

phase="0"
if [[ "${1:-}" == "--phase" ]]; then
  phase="${2:-0}"
fi

if ! command -v go >/dev/null 2>&1; then
  echo "error: go not found" >&2
  exit 1
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
BIN="$TMP/fenpod"
(cd packages/fenpod && go build -o "$BIN" ./cmd/fenpod)

# fail MSG — print and exit
fail() {
  echo "error: $*" >&2
  exit 1
}
# jget JSON FIELD [DEFAULT]
jget() {
  printf '%s' "${1:-{\}}" | "$BIN" json get "$2" --default "${3:-}"
}
# jhas JSON FIELD — field present and truthy
jhas() {
  printf '%s' "${1:-{\}}" | "$BIN" json exists "$2"
}

VER_JSON="$("$BIN" version --format json)"
FENPOD_EDITION="$(jget "$VER_JSON" edition community)"
[[ "$(jget "$VER_JSON" implementation)" == "go" ]] || fail "version implementation != go"
[[ -n "$(jget "$VER_JSON" version)" ]] || fail "version missing"
echo "host-contract: version OK ($(jget "$VER_JSON" version), edition $FENPOD_EDITION)"

DOC_JSON="$("$BIN" doctor --format json --skip-qemu-check)"
for key in ok host qemu windows_image catalog project next_steps; do
  printf '%s' "$DOC_JSON" | "$BIN" json get "$key" >/dev/null 2>&1 || fail "doctor json missing key: $key"
done
[[ "$(jget "$DOC_JSON" implementation)" == "go" ]] || fail "doctor json implementation != go"
echo "host-contract: doctor JSON keys OK"

# Defaults formerly asserted against the Python host (values captured 2026-11-17).
PATHS_JSON="$(env -u FENPOD_AGENT_USE_TASKS -u FENPOD_AGENT_TASKS_FALLBACK -u VM_HOSTNAME \
  -u FENPOD_ARTIFACT_HTTP_BASE -u GUEST_URL_CATALOG_ITEM_TIMEOUT_SEC "$BIN" paths --format json)"
expect_path() {
  local got
  got="$(jget "$PATHS_JSON" "$1")"
  [[ "$got" == "$2" ]] || fail "paths json $1=$got want $2"
}
expect_path windows_vm_relpath "packages/windows-vm"
expect_path artifact_http_base "http://10.0.2.2:18765/harness"
expect_path agent_use_tasks "true"
expect_path agent_tasks_fallback "false"
expect_path default_vm_hostname "fenpod-vm.local"
expect_path guest_url_catalog_item_timeout_sec "600"
echo "host-contract: paths/env defaults OK"

HELP_OUT="$("$BIN" help)"
for cmd in create-vm destroy-vm automate resume diagnose watch-setup guest-agent image setup-host quickstart update upgrade manual host unattend install-phase cache apply vm-screenshot vm-input guest-service guest-probe guest-recipe json validate-powershell; do
  grep -q "$cmd" <<<"$HELP_OUT" || fail "help missing command: $cmd"
done
echo "host-contract: help commands OK"

# catalog sources merge + cache mirror --from-state (offline)
printf 'dependencies: []\n' >"$TMP/target.yaml"
CACHE_OUT="$(FENPOD_SKIP_REMOTE_CATALOG=1 "$BIN" cache mirror --from-state "$TMP/target.yaml" --skip-toolchain --format json 2>&1)" || true
if grep -qE 'requires Fenpod Pro|is a Fenpod Pro feature' <<<"$CACHE_OUT"; then
  [[ "$FENPOD_EDITION" == "community" ]] || fail "cache mirror blocked unexpectedly for edition=$FENPOD_EDITION: $CACHE_OUT"
  echo "host-contract: cache mirror skipped (Community edition)"
else
  [[ "$(jget "$CACHE_OUT" implementation)" == "go" ]] && jhas "$CACHE_OUT" ok || fail "cache mirror json unexpected: $CACHE_OUT"
  echo "host-contract: cache mirror --from-state OK"
fi

SETUP_JSON="$("$BIN" setup-host --format json --skip-qemu-check)"
[[ "$(jget "$SETUP_JSON" implementation)" == "go" ]] && printf '%s' "$SETUP_JSON" | "$BIN" json get checks >/dev/null 2>&1 \
  || fail "setup-host json unexpected: $SETUP_JSON"
echo "host-contract: setup-host JSON OK"

RESUME_JSON="$("$BIN" resume --format json --vm-name host-contract-missing-vm)"
jhas "$RESUME_JSON" ok && [[ "$(jget "$RESUME_JSON" implementation)" == "go" ]] || fail "resume json unexpected: $RESUME_JSON"
jhas "$RESUME_JSON" recommendation.action || fail "resume recommendation.action missing"
echo "host-contract: resume JSON OK"

if [[ "$phase" -ge 6 ]]; then
  FS_JSON="$("$BIN" automate --from-scratch --format json --vm-name host-contract-fs-gate 2>/dev/null || true)"
  if jhas "$FS_JSON" ok; then fail "from-scratch without confirm should fail"; fi
  grep -Eqi 'confirm|allow_destroy' <<<"$(jget "$FS_JSON" message) $(jget "$FS_JSON" errors)" \
    || fail "from-scratch refuse message unexpected: $FS_JSON"
  echo "host-contract: from-scratch gate OK"

  test -x scripts/build-fenpod.sh
  test -f scripts/release-fenpod-host.sh
  test -f packaging/homebrew/fenpod-go.rb
  (cd packages/fenpod && go test ./internal/observability/ -count=1 -run 'TestRecordGuestControlRun|TestResolveGuestControlLogPath' >/dev/null)
  (cd packages/fenpod && go test ./internal/executor/apply/ ./internal/env/ -count=1 -run 'TestGuestScriptInstallsDryRun|TestGuestURLCatalogEnvTimeouts|TestDefaultVMHostname' >/dev/null)

  CREATE_JSON="$("$BIN" create-vm --dry-run --attended --no-system-provisioning --with-post-install --format json --vm-name host-contract-attended 2>/dev/null || true)"
  if grep -qi 'unknown flag' <<<"$CREATE_JSON"; then fail "create-vm rejected a flag: $CREATE_JSON"; fi
  if jhas "$CREATE_JSON" ok && jhas "$CREATE_JSON" dry_run; then
    [[ "$(jget "$CREATE_JSON" system_provisioning)" == "false" ]] || fail "system_provisioning should be false: $CREATE_JSON"
    jhas "$CREATE_JSON" with_post_install || fail "with_post_install missing: $CREATE_JSON"
  fi
  RETRY_OUT="$("$BIN" create-vm --dry-run --retry-unattended --format json --vm-name host-contract-retry 2>&1 || true)"
  if grep -qi 'unknown flag' <<<"$RETRY_OUT"; then fail "create-vm rejected --retry-unattended: $RETRY_OUT"; fi
  echo "host-contract: create-vm flag aliases OK"

  (cd packages/fenpod && go test ./internal/executor/apply/ -count=1 -run 'TestGuestScriptInstallsAgent' >/dev/null)

  DFS_JSON="$("$BIN" doctor --format json --skip-qemu-check --from-scratch --project "$REPO_ROOT/projects/test" 2>/dev/null || true)"
  printf '%s' "${DFS_JSON:-{\}}" | "$BIN" json get from_scratch.provisioning_iso >/dev/null 2>&1 \
    || fail "doctor --from-scratch missing from_scratch.provisioning_iso: $DFS_JSON"
  [[ "$(jget "$DFS_JSON" from_scratch.vm_name)" == fenpod-test-* ]] || fail "doctor --from-scratch vm_name want fenpod-test-*"
  echo "host-contract: doctor --from-scratch OK"

  test -f install.sh
  grep -q 'packaging/install.sh' install.sh
  grep -q 'WITH_HOST_TOOLS=1' packaging/install.sh
  grep -q '\-\-skip-host-tools' packaging/install.sh
  echo "host-contract: phase 6 artifacts OK"
fi
echo "host-contract: OK"
