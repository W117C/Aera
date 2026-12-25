#!/bin/bash
# Bundles Mole's shell core and Aera's structured bridges inside Aera.app/Contents/Resources
# so Aera.app works standalone without requiring a separate `mo` CLI installation.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DESKTOP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
MOLE_ROOT="$(cd "$DESKTOP_DIR/.." && pwd)"
APP_BUNDLE="${1:-$DESKTOP_DIR/build/bin/Aera.app}"

if [[ ! -d "$APP_BUNDLE" ]]; then
    echo "App bundle not found: $APP_BUNDLE" >&2
    exit 1
fi

RES_DIR="$APP_BUNDLE/Contents/Resources"
mkdir -p "$RES_DIR/mole/bin" "$RES_DIR/mole/lib" "$RES_DIR/bridge"

cp -R "$MOLE_ROOT/bin/"* "$RES_DIR/mole/bin/"
cp -R "$MOLE_ROOT/lib/"* "$RES_DIR/mole/lib/"
cp -R "$DESKTOP_DIR/bridge/"* "$RES_DIR/bridge/"
chmod +x "$RES_DIR/bridge/"*.sh "$RES_DIR/mole/bin/"*.sh 2> /dev/null || true

echo "Bundled Mole core & Aera bridges into $RES_DIR"
