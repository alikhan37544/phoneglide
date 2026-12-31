#!/bin/sh
# PhoneGlide portable Linux installer (user-local, no root required).
#
# Usage:
#   ./install.sh              install into ~/.local
#   PREFIX=/opt/phoneglide ./install.sh   install into a custom prefix
#   ./install.sh --uninstall  remove the user-local install
set -eu

PREFIX="${PREFIX:-$HOME/.local}"
BIN_DIR="$PREFIX/bin"
APP_DIR="$PREFIX/share/applications"
ICON_DIR="$PREFIX/share/icons/hicolor/512x512/apps"
DESKTOP_FILE="$APP_DIR/phoneglide.desktop"
ICON_FILE="$ICON_DIR/phoneglide.png"

if [ "${1:-}" = "--uninstall" ]; then
  rm -f "$BIN_DIR/phoneglide" "$BIN_DIR/phoneglide-desktop" "$DESKTOP_FILE" "$ICON_FILE"
  command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$APP_DIR" >/dev/null 2>&1 || true
  command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t "$PREFIX/share/icons/hicolor" >/dev/null 2>&1 || true
  echo "PhoneGlide removed from $PREFIX"
  exit 0
fi

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
DAEMON="$SCRIPT_DIR/phoneglide"
DESKTOP_BIN="$SCRIPT_DIR/phoneglide-desktop"
ICON_SRC="$SCRIPT_DIR/phoneglide.png"

for f in "$DAEMON" "$DESKTOP_BIN"; do
  if [ ! -f "$f" ]; then
    echo "error: missing $f — run this script from the extracted PhoneGlide bundle" >&2
    exit 1
  fi
done

mkdir -p "$BIN_DIR" "$APP_DIR" "$ICON_DIR"
install -m 755 "$DAEMON" "$BIN_DIR/phoneglide"
install -m 755 "$DESKTOP_BIN" "$BIN_DIR/phoneglide-desktop"
if [ -f "$ICON_SRC" ]; then
  install -m 644 "$ICON_SRC" "$ICON_FILE"
fi

sed "s|@EXEC@|$BIN_DIR/phoneglide-desktop|g" "$SCRIPT_DIR/phoneglide.desktop" > "$DESKTOP_FILE"
chmod 644 "$DESKTOP_FILE"

command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$APP_DIR" >/dev/null 2>&1 || true
command -v gtk-update-icon-cache >/dev/null 2>&1 && gtk-update-icon-cache -f -t "$PREFIX/share/icons/hicolor" >/dev/null 2>&1 || true

echo "PhoneGlide installed:"
echo "  app:    $BIN_DIR/phoneglide-desktop"
echo "  daemon: $BIN_DIR/phoneglide"
echo "  menu:   PhoneGlide (Applications / app launcher)"
case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) echo "Note: add $BIN_DIR to your PATH to use the phoneglide CLI from a terminal." ;;
esac
echo "Launch PhoneGlide from your app launcher, or run: $BIN_DIR/phoneglide-desktop"
