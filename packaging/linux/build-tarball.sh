#!/usr/bin/env bash
# Build the portable Linux tarball.
# Usage: build-tarball.sh <version> <desktop-binary> <daemon-binary> <icon.png> <outdir>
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
NAME="PhoneGlide-${VERSION}-linux-amd64"
DIR="$STAGE/$NAME"
mkdir -p "$DIR"
install -m 755 "$DESKTOP_BIN" "$DIR/phoneglide-desktop"
install -m 755 "$DAEMON_BIN" "$DIR/phoneglide"
install -m 644 "$ICON" "$DIR/phoneglide.png"
install -m 755 "$SCRIPT_DIR/install.sh" "$DIR/install.sh"
install -m 644 "$SCRIPT_DIR/phoneglide.desktop" "$DIR/phoneglide.desktop"
install -m 644 "$SCRIPT_DIR/README.txt" "$DIR/README.txt"
if [ -f "$REPO_ROOT/LICENSE" ]; then
  install -m 644 "$REPO_ROOT/LICENSE" "$DIR/LICENSE"
fi
mkdir -p "$OUTDIR"
tar -C "$STAGE" -czf "$OUTDIR/$NAME.tar.gz" "$NAME"
echo "built $OUTDIR/$NAME.tar.gz"
