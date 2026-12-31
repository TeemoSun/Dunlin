#!/usr/bin/env sh
# Copy the built front-end (frontend/dist) into the Go embed directory
# (backend/internal/webui/dist). Go's go:embed cannot reference ../frontend,
# so the bundle has to live inside the module before `go build`.
#
# Usage: scripts/sync-web.sh [source-dist] [target-dist]
# The script removes everything in the target except .gitkeep, then copies the
# source. It fails loudly when the bundle is missing files the Go server and
# docs rely on (index.html, assets/, fonts/, theme-init.js, mark.svg).
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
src=${1:-"$root/frontend/dist"}
dst=${2:-"$root/backend/internal/webui/dist"}

if [ ! -f "$src/index.html" ]; then
    echo "sync-web: $src/index.html not found; run 'npm ci && npm run build' in frontend/ first (make frontend)." >&2
    exit 1
fi

missing=0
for required in assets fonts theme-init.js mark.svg; do
    if [ ! -e "$src/$required" ]; then
        echo "sync-web: warning: expected bundle entry $src/$required is missing" >&2
        missing=1
    fi
done
if [ "$missing" -ne 0 ]; then
    echo "sync-web: the bundle does not look like a complete Vite production build." >&2
    exit 1
fi

# Verify at least one hashed JavaScript entry is referenced by index.html.
if ! grep -q '/assets/[^"]*\.js' "$src/index.html"; then
    echo "sync-web: error: $src/index.html does not reference a built /assets/*.js file." >&2
    echo "sync-web: this looks like the Vite dev index, not a production build." >&2
    exit 1
fi

mkdir -p "$dst"
# Clear stale assets so old hashed files do not accumulate in the binary, but
# keep the tracked .gitkeep marker.
find "$dst" -mindepth 1 -maxdepth 1 ! -name .gitkeep -exec rm -rf {} +
cp -R "$src"/. "$dst"/

echo "sync-web: copied $(find "$src" -type f | wc -l | tr -d ' ') files from $src to $dst"
