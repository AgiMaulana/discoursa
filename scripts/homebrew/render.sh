#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 4 ]]; then
  echo "Usage: $0 <version> <checksums.txt> <macos-gui-zip> <output-dir>" >&2
  exit 1
fi

VERSION="${1#v}"
CHECKSUMS_FILE="$2"
MACOS_ZIP="$3"
OUT_DIR="$4"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

[[ -f "$CHECKSUMS_FILE" ]] || { echo "Error: checksums file not found: $CHECKSUMS_FILE" >&2; exit 1; }
[[ -f "$MACOS_ZIP" ]] || { echo "Error: macOS GUI zip not found: $MACOS_ZIP" >&2; exit 1; }

sha_from_checksums() {
  local filename="$1"
  local sha
  sha="$(awk -v f="$filename" '$2 == f { print $1 }' "$CHECKSUMS_FILE")"
  if [[ ! "$sha" =~ ^[0-9a-f]{64}$ ]]; then
    echo "Error: could not find valid sha256 for $filename in $CHECKSUMS_FILE" >&2
    exit 1
  fi
  printf '%s' "$sha"
}

SHA_DARWIN_ARM64="$(sha_from_checksums "discoursa_${VERSION}_darwin_arm64.tar.gz")"
SHA_DARWIN_AMD64="$(sha_from_checksums "discoursa_${VERSION}_darwin_amd64.tar.gz")"
SHA_LINUX_ARM64="$(sha_from_checksums "discoursa_${VERSION}_linux_arm64.tar.gz")"
SHA_LINUX_AMD64="$(sha_from_checksums "discoursa_${VERSION}_linux_amd64.tar.gz")"
SHA_MACOS_GUI="$(shasum -a 256 "$MACOS_ZIP" | awk '{ print $1 }')"

if [[ ! "$SHA_MACOS_GUI" =~ ^[0-9a-f]{64}$ ]]; then
  echo "Error: invalid sha256 computed for $MACOS_ZIP" >&2
  exit 1
fi

mkdir -p "$OUT_DIR/Formula" "$OUT_DIR/Casks"

sed \
  -e "s/__VERSION__/${VERSION}/g" \
  -e "s/__SHA256_DARWIN_ARM64__/${SHA_DARWIN_ARM64}/g" \
  -e "s/__SHA256_DARWIN_AMD64__/${SHA_DARWIN_AMD64}/g" \
  -e "s/__SHA256_LINUX_ARM64__/${SHA_LINUX_ARM64}/g" \
  -e "s/__SHA256_LINUX_AMD64__/${SHA_LINUX_AMD64}/g" \
  "$SCRIPT_DIR/Formula/discoursa.rb" > "$OUT_DIR/Formula/discoursa.rb"

sed \
  -e "s/__VERSION__/${VERSION}/g" \
  -e "s/__SHA256__/${SHA_MACOS_GUI}/g" \
  "$SCRIPT_DIR/Casks/discoursa.rb" > "$OUT_DIR/Casks/discoursa.rb"

ruby -c "$OUT_DIR/Formula/discoursa.rb" >/dev/null
ruby -c "$OUT_DIR/Casks/discoursa.rb" >/dev/null

if grep -q '__[A-Z0-9_]*__' "$OUT_DIR/Formula/discoursa.rb" "$OUT_DIR/Casks/discoursa.rb"; then
  echo "Error: unreplaced template placeholders remain" >&2
  exit 1
fi

echo "Rendered Formula and Cask for v${VERSION}:"
echo "  darwin/arm64: ${SHA_DARWIN_ARM64}"
echo "  darwin/amd64: ${SHA_DARWIN_AMD64}"
echo "  linux/arm64:  ${SHA_LINUX_ARM64}"
echo "  linux/amd64:  ${SHA_LINUX_AMD64}"
echo "  macos gui:    ${SHA_MACOS_GUI}"
