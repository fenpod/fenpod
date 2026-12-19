#!/usr/bin/env bash
# Run the GitHub Actions CI jobs locally (Linux jobs of .github/workflows/ci.yml and
# nightly-e2e-tier3.yml), with the Go version CI pins, on a clean checkout of HEAD.
#
#   ./scripts/ci-local.sh                  # clean checkout of HEAD (no Pro overlay, like GitHub)
#   ./scripts/ci-local.sh --working-tree   # current tree: uncommitted changes + Pro overlay
#   ./scripts/ci-local.sh --parallel       # run the jobs at the same time (much faster)
#   ./scripts/ci-local.sh --job fenpod-agent --job powershell-syntax
#   ./scripts/ci-local.sh --list
#
# Jobs that need a GitHub Windows or macOS runner (fenpod-agent-windows, fenpod-tray-windows-arm,
# host-matrix on macOS) are not run; the Linux jobs cross-compile and vet for those targets.
#
# Environment:
#   FENPOD_CI_GO     Go toolchain for the pinned jobs (default: newest patch of the ci.yml version,
#                    e.g. go1.25.4; falls back to go<ver>.0 when go.dev is unreachable)
#   FENPOD_CI_KEEP=1 keep the temporary checkout and logs
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
CI_YML="$REPO_ROOT/.github/workflows/ci.yml"

ALL_JOBS=(fenpod-host fenpod-agent powershell-syntax host-matrix qemu-linux-smoke nightly-tier3 host-matrix-stable)
SKIPPED_JOBS="fenpod-agent-windows, fenpod-tray-windows-arm, host-matrix (macos-latest): need GitHub Windows/macOS runners"

usage() { sed -n '2,17p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; }

MODE=clean
PARALLEL=0
JOBS=()
while [[ $# -gt 0 ]]; do
  case "$1" in
    --working-tree) MODE=tree; shift ;;
    --parallel|-j) PARALLEL=1; shift ;;
    --job) JOBS+=("$2"); shift 2 ;;
    --job=*) JOBS+=("${1#--job=}"); shift ;;
    --list) printf '%s\n' "${ALL_JOBS[@]}"; echo "not run: $SKIPPED_JOBS"; exit 0 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown argument: $1" >&2; usage >&2; exit 2 ;;
  esac
done
[[ ${#JOBS[@]} -eq 0 ]] && JOBS=("${ALL_JOBS[@]}")
for j in "${JOBS[@]}"; do
  [[ " ${ALL_JOBS[*]} " == *" $j "* ]] || { echo "unknown job: $j (see --list)" >&2; exit 2; }
done

command -v go >/dev/null || { echo "error: go not found" >&2; exit 1; }
command -v git >/dev/null || { echo "error: git not found" >&2; exit 1; }

# --- Go toolchain: the version ci.yml pins most often (setup-go resolves its newest patch) ---
pinned="$(grep -oE 'go-version: *"[0-9]+\.[0-9]+"' "$CI_YML" | grep -oE '[0-9]+\.[0-9]+' | sort | uniq -c | sort -rn | awk 'NR==1{print $2}')"
[[ -n "$pinned" ]] || { echo "error: no go-version in $CI_YML" >&2; exit 1; }
CI_GO="${FENPOD_CI_GO:-}"
if [[ -z "$CI_GO" ]]; then
  CI_GO="$(curl -fsS --max-time 8 'https://go.dev/dl/?mode=json&include=all' 2>/dev/null |
    grep -oE "\"version\": *\"go${pinned//./\\.}(\.[0-9]+)?\"" | grep -oE "go[0-9.]+" |
    sort -t. -k3,3n | tail -1 || true)"
  [[ -n "$CI_GO" ]] || CI_GO="go${pinned}.0"
fi

# --- Workspace: a clean checkout of HEAD mirrors actions/checkout (no ignored files, no overlay) ---
TMP="$(mktemp -d "${TMPDIR:-/tmp}/fenpod-ci-local.XXXXXX")"
LOGS="$TMP/logs"
mkdir -p "$LOGS"
cleanup() {
  if [[ "$MODE" == clean && -d "$TMP/src" ]]; then
    git -C "$REPO_ROOT" worktree remove --force "$TMP/src" >/dev/null 2>&1 || true
  fi
  if [[ "${FENPOD_CI_KEEP:-0}" == 1 || "${FAILED:-0}" -gt 0 ]]; then
    echo "logs kept in $LOGS"
  else
    rm -rf "$TMP"
  fi
}
trap cleanup EXIT

if [[ "$MODE" == clean ]]; then
  git -C "$REPO_ROOT" worktree add --detach --quiet "$TMP/src" HEAD
  SRC="$TMP/src"
  dirty="$(git -C "$REPO_ROOT" status --porcelain | wc -l | tr -d ' ')"
  [[ "$dirty" -gt 0 ]] && echo "note: $dirty uncommitted change(s) are NOT tested (use --working-tree)"
else
  SRC="$REPO_ROOT"
fi

echo "Fenpod local CI: $(git -C "$REPO_ROOT" rev-parse --short HEAD) ($MODE), Go $CI_GO (ci.yml pins $pinned), host Go $(go env GOVERSION)"
echo "jobs: ${JOBS[*]}"
echo "not run: $SKIPPED_JOBS"

# --- Jobs (each mirrors the run: steps of its workflow job) ---
job_fenpod_host() {
  ./scripts/run-tests.sh --go-host
  ./scripts/run-tests.sh --go-host-smoke
  FENPOD_HOST_DIST="$TMP/dist/fenpod-host" ./scripts/release-fenpod-host.sh
}
job_fenpod_agent() {
  ./scripts/run-tests.sh --go-agent --build-agent
  cd packages/fenpod-agent
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o /dev/null ./...
  GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -o /dev/null ./...
  go vet ./...
}
job_powershell_syntax() { ./scripts/run-tests.sh --powershell; }
host_matrix_steps() {
  ./scripts/run-tests.sh --go-host --smoke --tardoc --split-pkg
  bash -n install.sh
  bash -n packaging/install.sh
  ./packaging/install.sh --help >/dev/null
  ./scripts/test-install-upgrade.sh
  test -f packaging/homebrew/fenpod-go.rb
}
job_host_matrix() { host_matrix_steps; }
# ci.yml runs host-matrix with go-version "stable": use the host toolchain for that variant.
job_host_matrix_stable() { GOTOOLCHAIN=local host_matrix_steps; }
job_qemu_linux_smoke() {
  ./scripts/run-tests.sh --qemu-linux
  FENPOD_HYPERVISOR=qemu ./scripts/run-tests.sh --setup-host
}
job_nightly_tier3() {
  (cd packages/fenpod && go test ./internal/scratch/... ./internal/executor/... ./internal/resume/... -count=1)
  FENPOD_AGENT_HOST_PORT=18766 ./scripts/agent-gate-checklist.sh || true
}

run_job() { # run_job JOB: runs one job, writes $LOGS/JOB.log and $LOGS/JOB.status
  local j="$1" fn="job_${1//-/_}" start=$SECONDS status
  if (cd "$SRC" && export GOTOOLCHAIN="$CI_GO" && set -euo pipefail && "$fn") >"$LOGS/$j.log" 2>&1; then
    status=pass
  else
    status=FAIL
  fi
  echo "$status $((SECONDS - start))" >"$LOGS/$j.status"
}

report_job() {
  local j="$1" status dur
  read -r status dur <"$LOGS/$j.status"
  printf '%-22s %s  (%ss)\n' "$j" "$status" "$dur"
  if [[ "$status" == FAIL ]]; then
    FAILED=$((FAILED + 1))
    echo "---- last 25 lines of $j ----"
    tail -25 "$LOGS/$j.log" | sed 's/^/  /'
    echo "----"
  fi
}

# Fetch the toolchain and modules once, so parallel jobs do not race to download them.
(cd "$SRC/packages/fenpod" && GOTOOLCHAIN="$CI_GO" go mod download) >"$LOGS/prepare.log" 2>&1 ||
  { echo "error: could not prepare Go $CI_GO (see $LOGS/prepare.log)" >&2; FAILED=1; exit 1; }

FAILED=0
if [[ "$PARALLEL" == 1 ]]; then
  for j in "${JOBS[@]}"; do run_job "$j" & done
  wait
  for j in "${JOBS[@]}"; do report_job "$j"; done
else
  for j in "${JOBS[@]}"; do run_job "$j"; report_job "$j"; done
fi

echo ""
if [[ "$FAILED" -gt 0 ]]; then
  echo "local CI: $FAILED of ${#JOBS[@]} job(s) failed"
  exit 1
fi
echo "local CI: all ${#JOBS[@]} job(s) passed"
