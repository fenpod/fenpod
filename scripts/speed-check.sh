#!/usr/bin/env bash
# Build a project's VM twice from scratch and report where the time went.
#
# Use it to check a host (macOS on Apple Silicon, Linux on x64 or ARM64) end to
# end: Windows Setup, the wait for Windows to settle, the software install, a
# rebuild, and a clean stop. It DESTROYS and rebuilds the VM it is given.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Default: this checkout's own build (built on first use), so the code you
# checked out is what gets measured, not an older installed fenpod.
FENPOD="${FENPOD:-$REPO_ROOT/scripts/fenpod}"
PROJECT="$REPO_ROOT/projects/dev-minimal"
VM_NAME="fenpod-speed-check"
WINDOWS_ISO=""
RUNS=2
KEEP=0

usage() {
  cat <<'USAGE'
Usage: scripts/speed-check.sh --windows-iso ISO [OPTIONS]

  Builds the VM from scratch, installs the project's software, then does it
  again, and prints how long each phase took in each run.

Options:
  --windows-iso ISO   Windows install ISO for this host's architecture (required)
  --project DIR       Project to build (default: projects/dev-minimal)
  --vm-name NAME      VM to create; it is destroyed first (default: fenpod-speed-check)
  --runs N            How many builds (default: 2; the second shows a rebuild)
  --keep              Leave the VM running at the end (default: stop and destroy it)
  -h, --help          Show this help

Environment:
  FENPOD              fenpod binary to test (default: this checkout's
                      scripts/fenpod, built with Go on first use)

Pro (saved installs, so the second build is a fast rebuild): put the Pro
overlay in this checkout first, then run with FENPOD_PRO_DEV=1:
  FENPOD_PRO_ROOT=../fenpod-pro scripts/sync-pro-overlay.sh pull
  FENPOD_PRO_DEV=1 scripts/speed-check.sh --windows-iso ISO
Without it the Community edition runs, and the second build is a full one.
USAGE
}

# need_value OPTION VALUE: an option's value must be given and not blank.
need_value() {
  case "$2" in
    ''|*[![:space:]]*) ;;
    *) set -- "$1" "" ;;
  esac
  if [ -z "$2" ] || [ "${2#--}" != "$2" ]; then
    echo "error: $1 needs a value" >&2
    exit 2
  fi
}

while [ $# -gt 0 ]; do
  case "$1" in
    --windows-iso|--project|--vm-name|--runs)
      [ $# -ge 2 ] || set -- "$1" ""
      need_value "$1" "$2"
      case "$1" in
        --windows-iso) WINDOWS_ISO="$2" ;;
        --project) PROJECT="$2" ;;
        --vm-name) VM_NAME="$2" ;;
        --runs) RUNS="$2" ;;
      esac
      shift 2 ;;
    --keep) KEEP=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown option: $1" >&2; usage >&2; exit 2 ;;
  esac
done
if [ -z "$WINDOWS_ISO" ] || [ ! -f "$WINDOWS_ISO" ]; then
  echo "error: --windows-iso must name an existing ISO file" >&2
  exit 2
fi
case "$RUNS" in ''|*[!0-9]*|0) echo "error: --runs must be a positive number" >&2; exit 2 ;; esac
if ! command -v "$FENPOD" >/dev/null 2>&1; then
  echo "error: $FENPOD not found (set FENPOD=/path/to/fenpod)" >&2
  exit 2
fi
# Build now (scripts/fenpod builds on first use), so a missing Go shows here.
if ! version_line="$("$FENPOD" version 2>/dev/null | head -n 1)" || [ -z "$version_line" ]; then
  echo "error: could not run $FENPOD (to build from this checkout, install Go: https://go.dev/dl/)" >&2
  exit 2
fi

OUT="$(mktemp -d "${TMPDIR:-/tmp}/fenpod-speed-check.XXXXXX")"
echo "Host:    $(uname -s) $(uname -m)"
echo "Fenpod:  $version_line"
echo "Project: $PROJECT"
echo "VM:      $VM_NAME (destroyed and rebuilt $RUNS time(s))"
echo "Logs:    $OUT"
echo

failed=0
run=1
while [ "$run" -le "$RUNS" ]; do
  log="$OUT/run-$run.log"
  echo "== Build $run of $RUNS (log: $log)"
  started=$(date +%s)
  rc=0
  "$FENPOD" project up --project "$PROJECT" --vm-name "$VM_NAME" --from-scratch --apply-guest \
    --confirm --windows-iso "$WINDOWS_ISO" --format text </dev/null >"$log" 2>&1 || rc=$?
  took=$(( $(date +%s) - started ))
  if [ "$rc" -ne 0 ]; then
    failed=1
    echo "   FAILED after ${took}s (exit $rc). Last lines:"
    tail -n 15 "$log" | sed 's/^/     /'
    break
  fi
  echo "   ok in ${took}s"
  # The summary project up prints: a title line, then one indented line per phase.
  awk '/^Where the time went/ {show=1; print "   " $0; next} show && /^  / {print "   " $0; next} {show=0}' "$log"
  if grep -q "^Reusing " "$log"; then
    echo "   $(grep -m1 "^Reusing " "$log")"
  elif [ "$run" -gt 1 ]; then
    case "$version_line" in
      *"(pro"*) echo "   NOTE: no saved install was reused, so this was a full build (see $log)" ;;
    esac
  fi
  run=$((run + 1))
done

echo
echo "== Stop"
stop_log="$OUT/stop.log"
if "$FENPOD" stop-vm --project "$PROJECT" --vm-name "$VM_NAME" --format json >"$stop_log" 2>&1; then
  if grep -q '"clean_shutdown": *true' "$stop_log"; then
    echo "   Windows shut down cleanly: $(grep -o '"message": *"[^"]*"' "$stop_log" | head -n 1 | cut -d'"' -f4)"
  else
    failed=1
    echo "   NOT a clean shutdown (see $stop_log)"
  fi
else
  failed=1
  echo "   stop-vm failed (see $stop_log)"
fi

if [ "$KEEP" -eq 0 ]; then
  "$FENPOD" destroy-vm --project "$PROJECT" --vm-name "$VM_NAME" --confirm >"$OUT/destroy.log" 2>&1 || echo "   note: destroy-vm failed (see $OUT/destroy.log)"
else
  echo "   VM kept: start it with: $FENPOD start-vm --project $PROJECT --vm-name $VM_NAME"
fi

echo
if [ "$failed" -ne 0 ]; then
  echo "RESULT: problems found — logs in $OUT"
  exit 1
fi
echo "RESULT: ok — logs in $OUT"
