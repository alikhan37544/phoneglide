#!/usr/bin/env bash
# Build a Debian/Ubuntu .deb for PhoneGlide.
# Usage: build-deb.sh <version> <desktop-binary> <daemon-binary> <icon.png> <outdir> [arch]
set -euo pipefail

VERSION="${1:?version required}"
DESKTOP_BIN="${2:?desktop binary required}"
DAEMON_BIN="${3:?daemon binary required}"
ICON="${4:?icon required}"
OUTDIR="${5:-dist}"
ARCH="${6:-amd64}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"

if ! command -v dpkg-deb >/dev/null 2>&1; then
  echo "dpkg-deb is required to build the .deb" >&2
  exit 1
fi

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT
ROOT="$STAGE/phoneglide_${VERSION}_${ARCH}"
mkdir -p "$ROOT/DEBIAN" "$ROOT/usr/bin" "$ROOT/usr/share/applications" \
  "$ROOT/usr/share/icons/hicolor/512x512/apps" "$ROOT/usr/share/doc/phoneglide"

install -m 755 "$DESKTOP_BIN" "$ROOT/usr/bin/phoneglide-desktop"
install -m 755 "$DAEMON_BIN" "$ROOT/usr/bin/phoneglide"
install -m 644 "$ICON" "$ROOT/usr/share/icons/hicolor/512x512/apps/phoneglide.png"
sed 's|@EXEC@|phoneglide-desktop|g' "$SCRIPT_DIR/phoneglide.desktop" > "$ROOT/usr/share/applications/phoneglide.desktop"
chmod 644 "$ROOT/usr/share/applications/phoneglide.desktop"
if [ -f "$REPO_ROOT/README.md" ]; then
  install -m 644 "$REPO_ROOT/README.md" "$ROOT/usr/share/doc/phoneglide/README.md"
fi
if [ -f "$REPO_ROOT/LICENSE" ]; then
  install -m 644 "$REPO_ROOT/LICENSE" "$ROOT/usr/share/doc/phoneglide/copyright"
fi

SIZE_KB="$(du -sk "$ROOT/usr" | awk '{print $1}')"
cat > "$ROOT/DEBIAN/control" <<EOF
Package: phoneglide
Version: ${VERSION}
Section: utils
Priority: optional
Architecture: ${ARCH}
Installed-Size: ${SIZE_KB}
Maintainer: PhoneGlide <alikhan37544@users.noreply.github.com>
Depends: libwebkit2gtk-4.1-0, libgtk-3-0, libayatana-appindicator3-1
Recommends: adb, scrcpy, libimobiledevice-utils, usbmuxd
Suggests: pymobiledevice3
Homepage: https://github.com/alikhan37544/phoneglide
Description: Local-first phone companion for Android and iOS
 PhoneGlide mirrors Android and iOS phones, opens each Android app in its own
 desktop window, transfers files, and connects over USB, Wi-Fi, phone hotspot,
 or Bluetooth-assisted setup. Everything runs locally; no cloud account is
 required.
EOF

cat > "$ROOT/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
fi
exit 0
EOF
cp "$ROOT/DEBIAN/postinst" "$ROOT/DEBIAN/postrm"
chmod 755 "$ROOT/DEBIAN/postinst" "$ROOT/DEBIAN/postrm"

mkdir -p "$OUTDIR"
OUT="$OUTDIR/PhoneGlide-${VERSION}-linux-${ARCH}.deb"
dpkg-deb --root-owner-group --build "$ROOT" "$OUT" >/dev/null
echo "built $OUT"
