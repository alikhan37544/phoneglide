#!/usr/bin/env bash
# Verifies the expected release artifacts exist, rejects unexpected files, and
# writes + verifies SHA256SUMS.txt.
# Usage: packaging/verify-release-artifacts.sh <version> <artifact-dir>
set -euo pipefail

VERSION="${1:?version required}"
DIR="${2:?artifact directory required}"

[ -d "$DIR" ] || { echo "artifact directory not found: $DIR" >&2; exit 1; }
cd "$DIR"

expected=(
  "PhoneGlide-${VERSION}-linux-amd64.tar.gz"
  "PhoneGlide-${VERSION}-linux-amd64.deb"
  "PhoneGlide-${VERSION}-windows-amd64-setup.exe"
  "PhoneGlide-${VERSION}-windows-amd64.zip"
  "PhoneGlide-${VERSION}-macos-universal.dmg"
  "PhoneGlide-${VERSION}-macos-universal.zip"
)

missing=()
for f in "${expected[@]}"; do
  if [ ! -s "$f" ]; then
    missing+=("$f")
  fi
done
if [ "${#missing[@]}" -gt 0 ]; then
  echo "missing or empty expected artifacts:" >&2
  printf '  %s\n' "${missing[@]}" >&2
  echo "present files:" >&2
  ls -la >&2
  exit 1
fi

for f in *; do
  [ -f "$f" ] || continue
  case "$f" in
    SHA256SUMS.txt|*.sig|*.asc) continue ;;
  esac
  found=0
  for e in "${expected[@]}"; do
    if [ "$f" = "$e" ]; then
      found=1
      break
    fi
  done
  if [ "$found" -eq 0 ]; then
    echo "unexpected artifact in release dir: $f" >&2
    ls -la >&2
    exit 1
  fi
done

: > SHA256SUMS.txt
for f in "${expected[@]}"; do
  sha256sum "$f" >> SHA256SUMS.txt
done

cat SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt
echo "Verified ${#expected[@]} expected release artifacts for ${VERSION}"
