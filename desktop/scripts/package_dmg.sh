#!/bin/bash
# Builds a self-contained Aera.app (with embedded Mole core, bridges, aera-core watchdog engine,
# and standalone ultra-light WebView-free AeraMenu.app menu bar helper) and packages a compressed DMG.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DESKTOP_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
VERSION="${AERA_VERSION:-0.1.0}"
ARCH="$(uname -m)"
APP_BUNDLE="$DESKTOP_DIR/build/bin/Aera.app"
HELPER_APP="$APP_BUNDLE/Contents/Helpers/AeraMenu.app"
OUT_DIR="$DESKTOP_DIR/build/dist"
DMG_NAME="Aera-${VERSION}-${ARCH}.dmg"
DMG_PATH="$OUT_DIR/$DMG_NAME"

export PATH="$(go env GOPATH)/bin:$PATH"

echo "==> Building production Aera.app (darwin/${ARCH})..."
(cd "$DESKTOP_DIR/frontend" && pnpm build)
(cd "$DESKTOP_DIR" && wails build)

echo "==> Building lightweight aera-core engine (launchd zero-resident watchdog)..."
(cd "$DESKTOP_DIR" && go build -ldflags="-s -w" -o "$APP_BUNDLE/Contents/MacOS/aera-core" ./cmd/aera-core)

echo "==> Building standalone ultra-light AeraMenu.app (WebView-free Cocoa menu bar helper)..."
rm -rf "$HELPER_APP"
mkdir -p "$HELPER_APP/Contents/MacOS"
(cd "$DESKTOP_DIR" && go build -ldflags="-s -w" -o "$HELPER_APP/Contents/MacOS/aera-menubar" ./cmd/aera-menubar)

cat > "$HELPER_APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>zh_CN</string>
	<key>CFBundleExecutable</key>
	<string>aera-menubar</string>
	<key>CFBundleIdentifier</key>
	<string>io.aera.menubar</string>
	<key>CFBundleInfoDictionaryVersion</key>
	<string>6.0</string>
	<key>CFBundleName</key>
	<string>AeraMenu</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>${VERSION}</string>
	<key>CFBundleVersion</key>
	<string>${VERSION}</string>
	<key>LSMinimumSystemVersion</key>
	<string>12.0</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSHighResolutionCapable</key>
	<true/>
</dict>
</plist>
EOF

echo "==> Bundling Mole core & Aera bridges into Aera.app..."
"$SCRIPT_DIR/bundle_resources.sh" "$APP_BUNDLE"

echo "==> Ad-hoc signing helper & main bundle..."
codesign --force --deep --sign - "$HELPER_APP" 2>/dev/null || true
codesign --force --deep --sign - "$APP_BUNDLE" 2>/dev/null || true

echo "==> Staging DMG layout..."
STAGE_DIR="$(mktemp -d)"
trap 'rm -rf "$STAGE_DIR"' EXIT
mkdir -p "$OUT_DIR"

cp -R "$APP_BUNDLE" "$STAGE_DIR/Aera.app"
ln -s /Applications "$STAGE_DIR/Applications"

rm -f "$DMG_PATH"
echo "==> Creating compressed disk image: $DMG_PATH"
hdiutil create \
    -volname "Aera ${VERSION}" \
    -srcfolder "$STAGE_DIR" \
    -ov \
    -format UDZO \
    -imagekey zlib-level=9 \
    "$DMG_PATH" > /dev/null

ls -lh "$DMG_PATH"
echo "Done: $DMG_PATH"
