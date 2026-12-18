#!/usr/bin/env bash
# G5.4 offline Go host smoke (no live QEMU / no VM destroy).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

if ! command -v go >/dev/null 2>&1; then
  echo "error: go not found" >&2
  exit 1
fi

echo "== go test fenpod-core =="
(cd packages/fenpod-core && go test ./... -count=1)

echo "== go test fenpod =="
(cd packages/fenpod && go test ./... -count=1)

echo "== host-contract =="
./scripts/host-contract.sh --phase 6

echo "== CLI smoke (dry / offline) =="
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
BIN="$TMP/fenpod"
SMOKE_FIXTURES="$REPO_ROOT/packages/fenpod/testdata/smoke"
(cd packages/fenpod && go build -o "$BIN" ./cmd/fenpod)
# Phase 6 dispatcher resolves to go when bin exists
./scripts/build-fenpod.sh >/dev/null
./scripts/fenpod version --format json | grep -q '"implementation": *"go"'

"$BIN" help >/dev/null
"$BIN" version --format json | grep -q '"implementation": *"go"'
FENPOD_EDITION="$("$BIN" version --format json | "$BIN" json get edition --default community)"
"$BIN" doctor --format json --skip-qemu-check | grep -q '"ok": *true'
"$BIN" setup-host --format json --skip-qemu-check | grep -q '"ok": *true'
QS_DIR="$TMP/qs-smoke"
"$BIN" quickstart "$QS_DIR" --yes --force --skip-host-tools --goal dev-minimal --format json | grep -q '"wrote_toml": *true'
test -f "$QS_DIR/fenpod.toml"
test -f "$QS_DIR/state/target.yaml"
"$BIN" upgrade --dry-run --format json | grep -q '"mode": *"source"'
"$BIN" image recommend --format json | grep -q '"recommended_id"'
"$BIN" manual --format json | grep -q '"commands"'
"$BIN" host legal show qemu --format json | grep -q '"tool_id"'
"$BIN" host legal list --format json | grep -q '"acceptances"'
"$BIN" host status qemu --format json | grep -q '"installed"'
"$BIN" host install qemu --dry-run --format json | grep -q '"status"'
"$BIN" setup-host --install --dry-run --skip-qemu-check --format json | grep -q '"implementation": *"go"'
"$BIN" catalog fetch --offline --format json | grep -q '"ok": *true'
"$BIN" image local sync --format=json | grep -q '"ok": *true'
# verify with a tiny fake iso when recommended id has no local file — expect actionable error
"$BIN" image verify --format=json 2>/dev/null | grep -q '"implementation": *"go"' || true
# image repack dry-run (fingerprint only; no xorriso)
ISO_SMOKE="$TMP/retail.iso"
XML_SMOKE="$TMP/Autounattend.xml"
printf 'iso' >"$ISO_SMOKE"
printf '%s\n' '<?xml version="1.0"?><unattend xmlns="urn:schemas-microsoft-com:unattend"></unattend>' >"$XML_SMOKE"
"$BIN" image repack --dry-run --format json --source-iso "$ISO_SMOKE" --unattend "$XML_SMOKE" --driver-tree "$TMP" | grep -q '"fingerprint"'
"$BIN" unattend render --format json -o "$TMP/Autounattend-out.xml" | grep -q '"path"'
"$BIN" automate --dry-run --format json --vm-name smoke-vm | grep -q '"ok": *true'
"$BIN" resume --format json --vm-name smoke-missing | grep -q '"recommendation"'
"$BIN" image list --format json | grep -q '"images"'
"$BIN" image list-local --format json | grep -q '"isos"'
"$BIN" image resolve win11-client-arm64 --format json | grep -q 'software-download\|microsoft_picker\|resolved'
"$BIN" image resolve-index "$ISO_SMOKE" --format json | grep -q '"index"'
"$BIN" image resolve-index "$ISO_SMOKE" --format text | grep -Eq '^[0-9]+$'
"$BIN" search chocolatey --format json --limit 10 | grep -q '"hits"'
"$BIN" catalog search git --section packages --limit 5 --format json | grep -q '"hits"'
"$BIN" image search arm64 --format json --limit 5 | grep -q '"hits"'
"$BIN" catalog show win11pro --format json | grep -q '"kind"'
"$BIN" image show win11-client-arm64 --format json | grep -q '"image"'
"$BIN" catalog resolve --image win11pro --format json | grep -q 'image_manifest_id\|windows_image'
INIT_SMOKE="$TMP/project-init-smoke"
"$BIN" project init "$INIT_SMOKE" --force --format json | grep -q '"toml_path"'
test -f "$INIT_SMOKE/fenpod.toml"
"$BIN" catalog source list --format json | grep -q '"sources"'
SRC_SMOKE="$TMP/catalog-source-smoke"
mkdir -p "$SRC_SMOKE"
printf '%s\n' '{"version":1,"packages":{},"windows_images":{},"host_tools":{}}' >"$SRC_SMOKE/fenpod-catalog.json"
"$BIN" catalog source add local-smoke "$SRC_SMOKE/fenpod-catalog.json" --project --workspace "$SRC_SMOKE" --priority 20
test -f "$SRC_SMOKE/catalog/sources.json"
"$BIN" catalog source list --workspace "$SRC_SMOKE" --format json | grep -q 'local-smoke'
VERIFY_SMOKE="$TMP/project-verify-smoke"
"$BIN" project init "$VERIFY_SMOKE" --force --format json | grep -q '"toml_path"'
mkdir -p "$VERIFY_SMOKE/scripts"
printf '%s\n' '#!/usr/bin/env bash' 'exit 0' >"$VERIFY_SMOKE/scripts/ok.sh"
chmod +x "$VERIFY_SMOKE/scripts/ok.sh"
# Point harness at this repo (tmp init cannot use relative ../../)
cat >"$VERIFY_SMOKE/fenpod.toml" <<EOF
fenpod_schema = 1

[harness]
root = "$REPO_ROOT"

[workspace]
root = "."

[shares]
harness = "fenpod"
workspace = "project"

[[deploy.steps]]
kind = "host-script"
recipe = "scripts/ok.sh"
EOF
FENPOD_HARNESS_ROOT="$REPO_ROOT" "$BIN" project verify "$VERIFY_SMOKE" --format json >"$TMP/project-verify.json"
grep -q '"ok": *true' "$TMP/project-verify.json"
ISO_CHECK="$TMP/check-update.iso"
printf 'iso' >"$ISO_CHECK"
# Avoid SIGPIPE under pipefail: write JSON then grep the file.
if ! "$BIN" image check-update ws2022-eval-x64 --local-iso "$ISO_CHECK" --format json >"$TMP/check-update.json" 2>"$TMP/check-update.err"; then
  echo "image check-update failed:" >&2; cat "$TMP/check-update.json" "$TMP/check-update.err" >&2; exit 1
fi
grep -Eq 'direct_fwlink|update_available|report' "$TMP/check-update.json"
"$BIN" help >"$TMP/help.txt" 2>&1
grep -q 'guest-service' "$TMP/help.txt"
! "$BIN" guest-service >/dev/null 2>&1
grep -q 'cache' "$TMP/help.txt"
grep -q 'vm-screenshot' "$TMP/help.txt"
grep -qE '(^|[[:space:]])apply([[:space:]]|$)' "$TMP/help.txt"
if [[ "$FENPOD_EDITION" == "community" ]]; then
  echo "go-host-smoke: cache commands skipped (Community edition)"
else
  "$BIN" cache status --format json >"$TMP/cache-status.json"
  grep -q '"root"' "$TMP/cache-status.json"
  printf '%s\n' 'dependencies: []' >"$TMP/empty-state.yaml"
  FENPOD_SKIP_REMOTE_CATALOG=1 "$BIN" cache mirror --from-state "$TMP/empty-state.yaml" --skip-toolchain --format json >"$TMP/cache-mirror.json"
  grep -q '"implementation": *"go"' "$TMP/cache-mirror.json"
  grep -q '"ok": *true' "$TMP/cache-mirror.json"
fi
"$BIN" catalog source list --format json >"$TMP/sources.json"
grep -q '"sources"' "$TMP/sources.json"
"$BIN" image releases list --format json >"$TMP/releases.json"
grep -q '"releases"' "$TMP/releases.json"
URL_MAN="$TMP/guest-url-catalog.json"
printf '%s\n' '{"version":1,"items":[{"url":"https://example.com/tool.exe","installer":"exe"}]}' >"$URL_MAN"
"$BIN" catalog validate-url-manifest "$URL_MAN" --format json >"$TMP/url-manifest.json"
grep -q '"ok": *true' "$TMP/url-manifest.json"
if [[ "$FENPOD_EDITION" != "community" ]]; then
PHASE_REF_PNG="$SMOKE_FIXTURES/phase-ref-red-32x24.png"
PHASE_TMPL="$TMP/install-phase-templates"
mkdir -p "$PHASE_TMPL"
# Temp user template store (avoid writing ~/.fenpod in CI/sandbox).
FENPOD_INSTALL_PHASE_USER_TEMPLATES="$PHASE_TMPL" "$BIN" install-phase capture-reference --png "$PHASE_REF_PNG" --phase display_uninitialized --locale en --image-manifest-id win11-client-arm64 --user-store --format json >"$TMP/phase-cap.json"
grep -q '"path"' "$TMP/phase-cap.json"
"$BIN" install-phase suggest --png "$PHASE_REF_PNG" --format json >"$TMP/phase-sug.json"
grep -Eq 'suggested_phase|phase' "$TMP/phase-sug.json"
else
  echo "go-host-smoke: install-phase skipped (Community edition)"
fi
"$BIN" catalog resolve git:latest --format json | grep -q '"packages"'
"$BIN" catalog download git:latest --dry-run --format json | grep -q '"results"'
"$BIN" catalog download vc-redist-x64:latest --dry-run --format json | grep -q 'would download\|vc_redist\|results'
"$BIN" trust key list --format json | grep -q '"keys"'
if [[ "$FENPOD_EDITION" != "community" ]]; then
# install-phase classify against a solid-black PNG (heuristic → display_uninitialized)
PHASE_PNG="$SMOKE_FIXTURES/phase-black-160x90.png"
"$BIN" install-phase classify --png "$PHASE_PNG" --locale en --image-manifest-id win11-client-arm64 --format json | grep -q 'display_uninitialized\|phase'
fi
STATE_SMOKE="$TMP/state-smoke"
mkdir -p "$STATE_SMOKE"
"$BIN" state init "$STATE_SMOKE" --force --format json | grep -q '"path"'
"$BIN" state add win11pro --workspace "$STATE_SMOKE" --format json | grep -q '"messages"'
"$BIN" state add git:latest --workspace "$STATE_SMOKE" --format json | grep -q '"messages"'
"$BIN" state show "$STATE_SMOKE" --format json | grep -q 'win11pro'
"$BIN" apply --state "$STATE_SMOKE/state/target.yaml" --dry-run --format json | grep -q 'host_ok\|host_steps\|pending_guest'
"$BIN" state remove win11pro --workspace "$STATE_SMOKE" --format json | grep -q '"ok": *true'
"$BIN" destroy-vm --dry-run --vm-name smoke-vm --format json | grep -q '"dry_run": *true'
"$BIN" destroy-vm --dry-run --project "$REPO_ROOT/projects/test" --format json | grep -q 'fenpod-test-'
"$BIN" vm-status --project "$REPO_ROOT/projects/test" --format json --no-probe | grep -q 'fenpod-test-'
"$BIN" create-vm --dry-run --project "$REPO_ROOT/projects/test" --windows-iso /nonexistent.iso --format json | grep -q 'fenpod-test-'
# guest CLIs accept --project (may fail closed without a running agent — only flag/parse)
"$BIN" guest-provision-check --project "$REPO_ROOT/projects/test" --format json >/tmp/gpc.json 2>/tmp/gpc.err || true
grep -Eq 'fenpod-test-|implementation|agent|guest' /tmp/gpc.json /tmp/gpc.err
DOC_FS="$("$BIN" doctor --format json --skip-qemu-check --from-scratch --project "$REPO_ROOT/projects/test" 2>/dev/null || true)"
DOC_FS_VM="$(printf '%s' "${DOC_FS:-{\}}" | "$BIN" json get from_scratch.vm_name --default "")"
[[ "$DOC_FS_VM" == fenpod-test-* ]]
"$BIN" create-vm --dry-run --windows-iso /nonexistent.iso --format json | grep -q '"dry_run": *true'

echo "== e2e-qemu-local G3.6 contract (no wipe) =="
bash -n "$REPO_ROOT/scripts/e2e-qemu-local.sh"
# Default host impl is Go after live G3.6 (2026-10-09).
if ! grep -q 'HOST_IMPL="\${FENPOD_HOST_IMPL:-go}"' "$REPO_ROOT/scripts/e2e-qemu-local.sh"; then
  echo "error: e2e-qemu-local.sh must default FENPOD_HOST_IMPL to go" >&2
  exit 1
fi
# --preflight is exclusive with destroy/apply flags
if "$REPO_ROOT/scripts/e2e-qemu-local.sh" --preflight --from-scratch >/dev/null 2>&1; then
  echo "error: e2e --preflight --from-scratch should exit non-zero" >&2
  exit 1
fi
# destroy gate without FENPOD_E2E_ALLOW_DESTROY
if env -u FENPOD_E2E_ALLOW_DESTROY "$REPO_ROOT/scripts/e2e-qemu-local.sh" --from-scratch >/dev/null 2>&1; then
  echo "error: e2e --from-scratch without FENPOD_E2E_ALLOW_DESTROY should exit non-zero" >&2
  exit 1
fi
"$BIN" project up --dry-run --project "$REPO_ROOT/projects/test" --format json | grep -q '"ok": *true'
"$BIN" project up --dry-run --from-scratch --project "$REPO_ROOT/projects/test" --format json | grep -q '"ok": *true'
# projects/test workspace id → fenpod-test-<arch> (not default fenpod-vm-<arch>)
EFF_VM="$("$BIN" project validate "$REPO_ROOT/projects/test" --format json | "$BIN" json get vm_name)"
echo "$EFF_VM" | grep -Eq '^fenpod-test-(arm64|amd64)$'
AUTO_VM="$("$BIN" automate --dry-run --project "$REPO_ROOT/projects/test" --format json | "$BIN" json get vm_name)"
[[ "$AUTO_VM" == "$EFF_VM" ]]
echo "effective VM name: $EFF_VM"
# from-scratch without confirm must fail closed when AllowDestroy unset
FS_GATE="$(
  env -u FENPOD_ALLOW_DESTROY -u FENPOD_E2E_ALLOW_DESTROY \
    "$BIN" project up --from-scratch --project "$REPO_ROOT/projects/test" --format json 2>/dev/null || true
)"
FS_GATE_JSON="${FS_GATE:-{\}}"
if printf '%s' "$FS_GATE_JSON" | "$BIN" json exists ok; then
  echo "error: project up --from-scratch without confirm/destroy env must fail" >&2
  exit 1
fi
FS_GATE_MSG="$(printf '%s' "$FS_GATE_JSON" | "$BIN" json get message --default "") $(printf '%s' "$FS_GATE_JSON" | "$BIN" json get automate --default "")"
grep -Eqi 'confirm|allow_destroy' <<<"$FS_GATE_MSG"
echo "e2e-qemu-local G3.6 contract: OK"

echo "go-host-smoke: OK"
