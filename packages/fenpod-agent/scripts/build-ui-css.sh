#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
UI="$ROOT/internal/agent/ui"
cd "$UI"
# Pinned: a floating ^4.x range let every machine regenerate app.css with a different
# tailwind banner/output, leaving a dirty tree after each agent build.
TAILWIND_VERSION="4.3.1"
installed="$(node -p "require('./node_modules/tailwindcss/package.json').version" 2>/dev/null || true)"
if [[ ! -d node_modules/@tailwindcss/cli ]] || [[ "$installed" != "$TAILWIND_VERSION" ]]; then
  echo "Installing UI dev dependencies (tailwindcss ${TAILWIND_VERSION})…" >&2
  npm install --no-save --no-package-lock \
    "@tailwindcss/cli@${TAILWIND_VERSION}" "tailwindcss@${TAILWIND_VERSION}" >&2
fi
echo "Building agent UI CSS…" >&2
npx --no-install tailwindcss -i ./static/input.css -o ./static/app.css --minify
