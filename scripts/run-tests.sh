#!/usr/bin/env bash
# Run offline tests locally (mirrors CI) or selected suites. Go only (no Python).
#
# Examples:
#   ./scripts/run-tests.sh                  # all offline suites (default)
#   ./scripts/run-tests.sh --quick          # Go agent + Go host tests only
#   ./scripts/run-tests.sh --go-agent       # fenpod-agent Go tests only
#   ./scripts/run-tests.sh --ci-mirror      # same targets as CI (no website, no live e2e)
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

RUN_GO_AGENT=0
RUN_GO_HOST=0
RUN_GO_HOST_SMOKE=0
RUN_BUILD_AGENT=0
RUN_TARDOC=0
RUN_SMOKE=0
RUN_SETUP_HOST=0
RUN_POWERSHELL=0
RUN_QEMU_LINUX=0
RUN_SPLIT_PKG=0
RUN_ALL=0
RUN_QUICK=0
RUN_CI_MIRROR=0

usage() {
  cat <<'EOF'
Usage: scripts/run-tests.sh [OPTIONS]

Run Fenpod harness offline tests (same suites as CI, unless noted).

Default (no flags): all offline suites - Go fenpod-agent, Go host (fenpod-core +
fenpod + CLI contracts), TARDOC offline checks, declarative state smoke,
setup-host smoke, PowerShell syntax when pwsh is installed.

Options:
  --all             Same as default
  --quick           Go fenpod-agent + Go host tests only
  --ci-mirror       All offline CI job targets (excludes website, live QEMU e2e, and GHA-only fenpod-agent-windows)
  --go-agent        go test ./... in packages/fenpod-agent
  --go-host         go test fenpod-core + fenpod; scripts/host-contract.sh
  --go-host-smoke   G5.4 offline Go CLI smoke (scripts/go-host-smoke.sh)
  --build-agent     Cross-compile fenpod-agent (packages/fenpod-agent/scripts/build.sh)
  --tardoc          TARDOC offline checks via Go tardoc-validate (skipped without Pro overlay)
  --smoke           fenpod validate-state / apply-state --dry-run
  --setup-host      setup-host --skip-qemu-check (offline toolchain smoke)
  --powershell      Validate all repo PowerShell (ASCII + pwsh parse; requires pwsh)
  --qemu-linux      Go QEMU launch/argv tests (packages/fenpod/internal/qemu/...)
  --split-pkg       Pro overlay Go vet + tests (skipped without Pro overlay)
  -h, --help        Show this help

Live VM e2e (not CI):
  ./scripts/e2e-qemu-local.sh --skip-vm          # Tier 2 gates on a running VM
  FENPOD_E2E_ALLOW_DESTROY=1 ./scripts/e2e-qemu-local.sh --from-scratch

Environment:
  FENPOD_SKIP_QEMU_CHECK=1   Used by --setup-host (same as CI)
EOF
}

log_section() {
  echo ""
  echo "==> $*"
  echo ""
}

require_go() {
  if ! command -v go >/dev/null 2>&1; then
    echo "error: go not found (required for the Go test suites)" >&2
    echo "  macOS: brew install go" >&2
    exit 1
  fi
}

# check_gofmt DIR... fails when gofmt would reformat any .go file under DIR (the Pro overlay
# under packages/fenpod/pro is checked by run_split_pkg, since it is edited in fenpod-pro).
check_gofmt() {
  local bad
  bad="$(gofmt -l "$@" | grep -v '^packages/fenpod/pro/' || true)"
  if [[ -n "$bad" ]]; then
    echo "error: gofmt would reformat these files (run: gofmt -w <file>):" >&2
    printf '  %s\n' $bad >&2
    return 1
  fi
}

run_go_agent() {
  require_go
  log_section "Go: fenpod-agent (gofmt + go test ./...)"
  check_gofmt packages/fenpod-agent
  (cd packages/fenpod-agent && go test ./...)
}

run_go_host() {
  require_go
  log_section "Go: fenpod-core + fenpod host (gofmt + go test)"
  check_gofmt packages/fenpod-core packages/fenpod
  (cd packages/fenpod-core && go test ./... -count=1)
  (cd packages/fenpod && go test ./... -count=1)
  log_section "host-contract (Go CLI JSON contracts)"
  ./scripts/host-contract.sh --phase 6
}

run_go_host_smoke() {
  require_go
  log_section "Go host offline smoke (G5.4)"
  ./scripts/go-host-smoke.sh
}

run_build_agent() {
  require_go
  log_section "Go: cross-compile fenpod-agent"
  (cd packages/fenpod-agent && ./scripts/build.sh)
}

pro_overlay_present() {
  [[ -f packages/fenpod/pro/register/register.go ]]
}

run_tardoc() {
  if ! pro_overlay_present; then
    log_section "TARDOC offline checks - skipped (no Pro overlay; sync-pro-overlay.sh pull)"
    return 0
  fi
  log_section "TARDOC offline checks (Go: fenpod tardoc-validate --offline-only)"
  local bin
  bin="$(mktemp -d)/fenpod-pro"
  (cd packages/fenpod && GOWORK=off go build -tags fenpod_pro -o "$bin" ./cmd/fenpod)
  FENPOD_PRO_DEV=1 "$bin" tardoc-validate --offline-only --repo-root "$REPO_ROOT"
  rm -rf "$(dirname "$bin")"
}

fenpod_host_cli() {
  require_go
  echo "$REPO_ROOT/scripts/fenpod"
}

run_smoke() {
  log_section "Declarative state smoke (Go host)"
  local cli demo
  cli="$(fenpod_host_cli)"
  demo="$REPO_ROOT/examples/state/demo-minimal-windows.json"
  "$cli" validate-state "$demo"
  "$cli" apply-state --state "$demo" --dry-run
}

run_setup_host() {
  log_section "setup-host via Go host (toolchain only; skip QEMU on runners)"
  local cli out
  cli="$(fenpod_host_cli)"
  # setup-host prints JSON then may exit non-zero when ok=false; capture stdout first.
  set +e
  out="$(FENPOD_SKIP_QEMU_CHECK=1 "$cli" setup-host --skip-qemu-check --format json 2>/dev/null)"
  set -e
  if ! printf '%s' "$out" | "$cli" json exists ok 2>/dev/null; then
    echo "setup-host failed (expected top-level ok:true)" >&2
    printf '%s\n' "$out" | head -c 2000 >&2 || true
    return 1
  fi
}

run_powershell() {
  log_section "PowerShell syntax (all repo .ps1/.cmd)"
  ./scripts/check-powershell-syntax.sh
}

run_qemu_linux() {
  require_go
  log_section "Go: QEMU launch profile + argv tests"
  (cd packages/fenpod && go test ./internal/qemu/... -count=1)
}

# Pro workload code (formerly the sumex-ref-env / tardoc-engine Python packages) is Go
# in the Pro overlay: vet + test it with the fenpod_pro tag.
run_split_pkg() {
  if ! pro_overlay_present; then
    log_section "Pro overlay Go tests - skipped (no Pro overlay)"
    return 0
  fi
  log_section "Pro overlay Go tests (fenpod_pro)"
  local bad
  bad="$(gofmt -l packages/fenpod/pro || true)"
  if [[ -n "$bad" ]]; then
    echo "error: gofmt would reformat these Pro files (fix them in fenpod-pro, then pull):" >&2
    printf '  %s\n' $bad >&2
    return 1
  fi
  (cd packages/fenpod && GOWORK=off go vet -tags fenpod_pro ./... && GOWORK=off go test -tags fenpod_pro ./pro/...)
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --all) RUN_ALL=1; shift ;;
    --quick) RUN_QUICK=1; shift ;;
    --ci-mirror) RUN_CI_MIRROR=1; shift ;;
    --go-agent) RUN_GO_AGENT=1; shift ;;
    --go-host) RUN_GO_HOST=1; shift ;;
    --go-host-smoke) RUN_GO_HOST_SMOKE=1; shift ;;
    --build-agent) RUN_BUILD_AGENT=1; shift ;;
    --tardoc) RUN_TARDOC=1; shift ;;
    --smoke) RUN_SMOKE=1; shift ;;
    --setup-host) RUN_SETUP_HOST=1; shift ;;
    --powershell) RUN_POWERSHELL=1; shift ;;
    --qemu-linux) RUN_QEMU_LINUX=1; shift ;;
    --split-pkg) RUN_SPLIT_PKG=1; shift ;;
    --python|--install-deps)
      echo "note: $1 is obsolete (the Python suites were removed); ignoring" >&2
      shift
      ;;
    -h|--help) usage; exit 0 ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ "$RUN_ALL" -eq 0 && "$RUN_QUICK" -eq 0 && "$RUN_CI_MIRROR" -eq 0 \
  && "$RUN_GO_AGENT" -eq 0 && "$RUN_GO_HOST" -eq 0 && "$RUN_GO_HOST_SMOKE" -eq 0 && "$RUN_BUILD_AGENT" -eq 0 \
  && "$RUN_TARDOC" -eq 0 && "$RUN_SMOKE" -eq 0 && "$RUN_SETUP_HOST" -eq 0 \
  && "$RUN_POWERSHELL" -eq 0 && "$RUN_QEMU_LINUX" -eq 0 && "$RUN_SPLIT_PKG" -eq 0 ]]; then
  RUN_ALL=1
fi

if [[ "$RUN_ALL" -eq 1 ]]; then
  RUN_GO_AGENT=1
  RUN_GO_HOST=1
  RUN_TARDOC=1
  RUN_SMOKE=1
  RUN_SETUP_HOST=1
  if command -v pwsh >/dev/null 2>&1; then
    RUN_POWERSHELL=1
  else
    echo "note: pwsh not found - skipping PowerShell syntax (install pwsh or use --powershell after installing)"
  fi
fi

if [[ "$RUN_QUICK" -eq 1 ]]; then
  RUN_GO_AGENT=1
  RUN_GO_HOST=1
fi

if [[ "$RUN_CI_MIRROR" -eq 1 ]]; then
  RUN_GO_AGENT=1
  RUN_GO_HOST=1
  RUN_BUILD_AGENT=1
  RUN_TARDOC=1
  RUN_SMOKE=1
  RUN_SETUP_HOST=1
  RUN_SPLIT_PKG=1
  RUN_POWERSHELL=1
fi

[[ "$RUN_GO_AGENT" -eq 1 ]] && run_go_agent
[[ "$RUN_GO_HOST" -eq 1 ]] && run_go_host
[[ "$RUN_GO_HOST_SMOKE" -eq 1 ]] && run_go_host_smoke
[[ "$RUN_BUILD_AGENT" -eq 1 ]] && run_build_agent
[[ "$RUN_TARDOC" -eq 1 ]] && run_tardoc
[[ "$RUN_SMOKE" -eq 1 ]] && run_smoke
[[ "$RUN_SETUP_HOST" -eq 1 ]] && run_setup_host
[[ "$RUN_SPLIT_PKG" -eq 1 ]] && run_split_pkg
[[ "$RUN_POWERSHELL" -eq 1 ]] && run_powershell
[[ "$RUN_QEMU_LINUX" -eq 1 ]] && run_qemu_linux

log_section "Done"
