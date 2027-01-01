#!/usr/bin/env bash
# Build PhoneGlide.app, a zip, and a DMG on macOS.
# Usage: build-app.sh <version> <universal-desktop-binary> <universal-daemon-binary> <icon.icns> <outdir>
set -euo pipefail

VERSION="${1:?version required}"
DESKTOP_BIN="${2:?desktop binary required}"
DAEMON_BIN="${3:?daemon binary required}"
ICON="${4:?icon required}"
OUTDIR="${5:-dist}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
APP="$STAGE/PhoneGlide.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
install -m 755 "$DESKTOP_BIN" "$APP/Contents/MacOS/PhoneGlide"
install -m 755 "$DAEMON_BIN" "$APP/Contents/MacOS/phoneglide-daemon"
install -m 644 "$ICON" "$APP/Contents/Resources/icon.icns"
if [ -f "$SCRIPT_DIR/README.txt" ]; then
  install -m 644 "$SCRIPT_DIR/README.txt" "$APP/Contents/Resources/README.txt"
fi
if [ -f "$REPO_ROOT/LICENSE" ]; then
  install -m 644 "$REPO_ROOT/LICENSE" "$APP/Contents/Resources/LICENSE.txt"
fi
sed "s|__VERSION__|$VERSION|g" "$SCRIPT_DIR/Info.plist" > "$APP/Contents/Info.plist"
printf 'APPL????' > "$APP/Contents/PkgInfo"

# Ad-hoc sign so the app launches on the build machine and avoids the
# "damaged" Gatekeeper error. Public releases are not Developer ID notarized;
# users may need to right-click > Open the first time.
if command -v codesign >/dev/null 2>&1; then
  codesign --force --deep --sign - "$APP" >/dev/null 2>&1 || true
fi

mkdir -p "$OUTDIR"
ZIP="$OUTDIR/PhoneGlide-${VERSION}-macos-universal.zip"
rm -f "$ZIP"
ditto -c -k --sequesterRsrc --keepParent "$APP" "$ZIP"
echo "built $ZIP"

if command -v hdiutil >/dev/null 2>&1; then
  DMG_STAGE="$STAGE/dmg"
  mkdir -p "$DMG_STAGE"
  cp -R "$APP" "$DMG_STAGE/PhoneGlide.app"
  ln -s /Applications "$DMG_STAGE/Applications"
  DMG="$OUTDIR/PhoneGlide-${VERSION}-macos-universal.dmg"
  rm -f "$DMG"
  hdiutil create -volname "PhoneGlide ${VERSION}" -srcfolder "$DMG_STAGE" -ov -format UDZO "$DMG" >/dev/null
  echo "built $DMG"
fi
