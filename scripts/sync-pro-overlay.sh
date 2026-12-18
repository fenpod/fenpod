#!/usr/bin/env bash
# Sync private fenpod-pro checkout ↔ local Pro overlays used by -tags fenpod_pro builds.
#
#   FENPOD_PRO_ROOT=../fenpod-pro ./scripts/sync-pro-overlay.sh pull
#   FENPOD_PRO_ROOT=../fenpod-pro ./scripts/sync-pro-overlay.sh push
#
# pull also materializes workload packs into projects/ (and optional packages/) so
# harness.root = "../.." and legacy scripts keep working. Community git tracks only
# stub READMEs under those project dirs (see .gitignore); pull never overwrites
# a git-tracked stub README, so the Community tree stays clean after materializing.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PRO_ROOT="${FENPOD_PRO_ROOT:-$REPO_ROOT/../fenpod-pro}"
HOST_DST="$REPO_ROOT/packages/fenpod/pro"
AGENT_DST="$REPO_ROOT/packages/fenpod-agent/pro"
# Workload pack names come from the Pro checkout (workloads/projects/*, workloads/packages/*),
# so this Community script names no private pack. Packs without a Community stub are
# added to the local .git/info/exclude on pull so their bodies are never committed here.
WORKLOAD_PROJECTS=()
WORKLOAD_PACKAGES=()
load_workload_names() {
  local d
  WORKLOAD_PROJECTS=()
  WORKLOAD_PACKAGES=()
  for d in "$PRO_ROOT"/workloads/projects/*/; do
    [[ -d "$d" ]] && WORKLOAD_PROJECTS+=("$(basename "$d")")
  done
  for d in "$PRO_ROOT"/workloads/packages/*/; do
    [[ -d "$d" ]] && WORKLOAD_PACKAGES+=("$(basename "$d")")
  done
}

# Keep materialized pack bodies out of Community commits (local-only ignore rules).
exclude_materialized() {
  local exclude name
  exclude="$(git -C "$REPO_ROOT" rev-parse --git-path info/exclude)"
  [[ "$exclude" = /* ]] || exclude="$REPO_ROOT/$exclude"
  mkdir -p "$(dirname "$exclude")"
  touch "$exclude"
  for name in "${WORKLOAD_PROJECTS[@]}"; do
    grep -qxF "/projects/$name/" "$exclude" || echo "/projects/$name/" >>"$exclude"
  done
  for name in "${WORKLOAD_PACKAGES[@]}"; do
    grep -qxF "/packages/$name/" "$exclude" || echo "/packages/$name/" >>"$exclude"
  done
}

usage() {
  echo "usage: $0 pull|push" >&2
  echo "  pull  copy from FENPOD_PRO_ROOT into packages/*/pro and materialize projects+packages" >&2
  echo "  push  harvest projects/packages into workloads, then copy packages/*/pro → FENPOD_PRO_ROOT" >&2
  exit 2
}

RSYNC_EXCLUDES=(
  --exclude '.git'
  --exclude '.fenpod'
  --exclude '__pycache__'
  --exclude '*.pyc'
  --exclude '.pytest_cache'
  --exclude 'build'
)

# Echo rsync args that protect a git-tracked Community stub README in $1 (repo-relative).
# Anchored to the top level so nested READMEs in the pack are still synced; excluded
# files are also spared by --delete.
stub_readme_excludes() {
  if git -C "$REPO_ROOT" ls-files --error-unmatch "$1/README.md" >/dev/null 2>&1; then
    echo "--exclude=/README.md"
  fi
}

# Gitignored paths in a materialized dir (local clones such as repo/, symlinked checkouts,
# build output) are not part of the Pro pack and must survive pull's --delete. Seed the
# destination .gitignore from the source first so the current rules apply on both sides.
GITIGNORE_FILTER=(--filter=':- .gitignore')
seed_gitignore() {
  local src="$1" dst="$2"
  if [[ -f "$src/.gitignore" ]]; then
    cp -p "$src/.gitignore" "$dst/.gitignore"
  fi
}

# A workload package dir holds pack content when it has anything besides the Community
# stub README (packages are no longer Python projects, so pyproject.toml is not a marker).
has_pack_content() {
  local dir="$1" entry
  [[ -d "$dir" ]] || return 1
  for entry in "$dir"/* "$dir"/.[!.]*; do
    [[ -e "$entry" || -L "$entry" ]] || continue
    [[ "$(basename "$entry")" == "README.md" ]] && continue
    return 0
  done
  return 1
}

materialize_projects() {
  local src_root="$1"
  local name src dst
  for name in "${WORKLOAD_PROJECTS[@]}"; do
    src="$src_root/projects/$name"
    dst="$REPO_ROOT/projects/$name"
    if [[ -d "$src" && -f "$src/fenpod.toml" ]]; then
      mkdir -p "$dst"
      seed_gitignore "$src" "$dst"
      # shellcheck disable=SC2046
      rsync -a --delete "${RSYNC_EXCLUDES[@]}" "${GITIGNORE_FILTER[@]}" $(stub_readme_excludes "projects/$name") "$src"/ "$dst"/
      echo "  materialized projects/$name"
    fi
  done
}

materialize_packages() {
  local src_root="$1"
  local name src dst
  for name in "${WORKLOAD_PACKAGES[@]}"; do
    src="$src_root/packages/$name"
    dst="$REPO_ROOT/packages/$name"
    if has_pack_content "$src"; then
      mkdir -p "$dst"
      seed_gitignore "$src" "$dst"
      # shellcheck disable=SC2046
      rsync -a --delete "${RSYNC_EXCLUDES[@]}" "${GITIGNORE_FILTER[@]}" $(stub_readme_excludes "packages/$name") "$src"/ "$dst"/
      echo "  materialized packages/$name"
    fi
  done
}

harvest_projects() {
  local dst_root="$1"
  local name src dst
  mkdir -p "$dst_root/projects"
  for name in "${WORKLOAD_PROJECTS[@]}"; do
    src="$REPO_ROOT/projects/$name"
    dst="$dst_root/projects/$name"
    if [[ -f "$src/fenpod.toml" ]]; then
      mkdir -p "$dst"
      # Keep the Pro overlay README when Community only has a stub in projects/.
      rsync -a --delete "${RSYNC_EXCLUDES[@]}" --exclude 'README.md' "$src"/ "$dst"/
      echo "  harvested projects/$name → workloads"
    fi
  done
}

harvest_packages() {
  local dst_root="$1"
  local name src dst
  mkdir -p "$dst_root/packages"
  for name in "${WORKLOAD_PACKAGES[@]}"; do
    src="$REPO_ROOT/packages/$name"
    dst="$dst_root/packages/$name"
    if has_pack_content "$src"; then
      mkdir -p "$dst"
      rsync -a --delete "${RSYNC_EXCLUDES[@]}" --exclude 'README.md' "$src"/ "$dst"/
      echo "  harvested packages/$name → workloads"
    fi
  done
}

cmd="${1:-}"
[[ -n "$cmd" ]] || usage

case "$cmd" in
  pull)
    if [[ ! -d "$PRO_ROOT" ]]; then
      echo "error: FENPOD_PRO_ROOT not found: $PRO_ROOT" >&2
      exit 1
    fi
    mkdir -p "$HOST_DST" "$AGENT_DST"
    rsync -a --delete \
      --exclude '.git' \
      --exclude 'agent' \
      "$PRO_ROOT"/ "$HOST_DST"/
    if [[ -d "$PRO_ROOT/agent" ]]; then
      rsync -a --delete --exclude '.git' "$PRO_ROOT/agent"/ "$AGENT_DST"/
    fi
    echo "Pulled Pro overlay from $PRO_ROOT"
    load_workload_names
    exclude_materialized
    if [[ -d "$HOST_DST/workloads/projects" ]]; then
      materialize_projects "$HOST_DST/workloads"
    fi
    if [[ -d "$HOST_DST/workloads/packages" ]]; then
      materialize_packages "$HOST_DST/workloads"
    fi
    ;;
  push)
    load_workload_names
    mkdir -p "$HOST_DST/workloads"
    harvest_projects "$HOST_DST/workloads"
    harvest_packages "$HOST_DST/workloads"
    mkdir -p "$PRO_ROOT/agent"
    rsync -a --delete \
      --exclude '.git' \
      "$HOST_DST"/ "$PRO_ROOT"/
    # Host tree should not nest agent; keep agent separately.
    rm -rf "$PRO_ROOT/agentregister" "$PRO_ROOT/toolchain" 2>/dev/null || true
    rsync -a --delete --exclude '.git' "$AGENT_DST"/ "$PRO_ROOT/agent"/
    echo "Pushed Pro overlay to $PRO_ROOT"
    ;;
  *)
    usage
    ;;
esac
