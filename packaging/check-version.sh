#!/usr/bin/env bash
# Verifies that every release version declaration agrees.
# Usage: packaging/check-version.sh [expected-version]
# If no version is passed, the version in internal/core/core.go is used.
# When GITHUB_REF_NAME is a v* tag, the tag must match the expected version.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

fail() {
  echo "version check failed: $*" >&2
  exit 1
}

core_version="$(sed -n 's/^const Version = "\([^"]*\)".*/\1/p' internal/core/core.go | tr -d '\r' | head -n 1)"
[ -n "$core_version" ] || fail "could not read Version from internal/core/core.go"

EXPECTED="${1:-$core_version}"
[ -n "$EXPECTED" ] || fail "expected version is empty"

if [ -n "${GITHUB_REF_NAME:-}" ] && [[ "${GITHUB_REF_NAME}" == v* ]]; then
  tag_version="${GITHUB_REF_NAME#v}"
  [ "$tag_version" = "$EXPECTED" ] || fail "tag ${GITHUB_REF_NAME} does not match expected version ${EXPECTED}"
fi

check_fixed() {
  local file="$1" text="$2" label="$3"
  [ -f "$file" ] || fail "missing file: $file"
  tr -d '\r' < "$file" | grep -Fqx -- "$text" || fail "$label ($file) is missing line: $text"
}

check_match() {
  local file="$1" pattern="$2" label="$3"
  [ -f "$file" ] || fail "missing file: $file"
  tr -d '\r' < "$file" | grep -Eq -- "$pattern" || fail "$label ($file) does not match version ${EXPECTED}"
}

check_fixed "internal/core/core.go" "const Version = \"${EXPECTED}\"" "Go core Version"
check_match "desktop/Cargo.toml" "^version = \"${EXPECTED}\"$" "desktop/Cargo.toml package version"
check_match "desktop/tauri.conf.json" "\"version\"[[:space:]]*:[[:space:]]*\"${EXPECTED}\"" "desktop/tauri.conf.json version"
check_match "Makefile" "^VERSION \\?= ${EXPECTED}$" "Makefile VERSION"
check_match "packaging/windows/PhoneGlide.nsi" "^[[:space:]]*!define VERSION \"${EXPECTED}\"$" "NSIS default VERSION"
check_match "packaging/linux/README.txt" "^PhoneGlide ${EXPECTED} " "Linux README version"
check_match "packaging/windows/README.txt" "^PhoneGlide ${EXPECTED} " "Windows README version"
check_match "packaging/macos/README.txt" "^PhoneGlide ${EXPECTED} " "macOS README version"
check_match "RELEASE_NOTES.md" "^# PhoneGlide ${EXPECTED}$" "RELEASE_NOTES.md version"
check_match "docs/INSTALL.md" "^# PhoneGlide ${EXPECTED} " "docs/INSTALL.md version"
check_match "README.md" "\*\*Version ${EXPECTED}\*\*" "README.md version"
check_match "packaging/windows/README.txt" "PhoneGlide-${EXPECTED}-windows-amd64-setup\\.exe" "Windows README installer name"
check_match "docs/INSTALL.md" "PhoneGlide-${EXPECTED}-windows-amd64-setup\\.exe" "docs/INSTALL.md installer name"

cmp -s LICENSE packaging/windows/LICENSE.txt || fail "packaging/windows/LICENSE.txt is out of sync with LICENSE"

[ -f "desktop/Cargo.lock" ] || fail "missing file: desktop/Cargo.lock"
awk -v want="$EXPECTED" '
  { sub(/\r$/, "") }
  /^name = "phoneglide-desktop"$/ { found = 1; next }
  found && /^version = / {
    ok = ($0 == "version = \"" want "\"")
    exit
  }
  found && /^\[/ { exit }
  END {
    if (!ok) exit 1
  }
' desktop/Cargo.lock || fail "desktop/Cargo.lock phoneglide-desktop package version is not ${EXPECTED}"

echo "Version consistency OK: ${EXPECTED}"
