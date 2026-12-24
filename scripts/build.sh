#!/bin/sh
# Builds release binaries for every supported platform into dist/.
# Usage: scripts/build.sh [version]
set -eu
cd "$(dirname "$0")/.."
VERSION="${1:-$(git describe --tags --always 2>/dev/null || echo dev)}"
VERSION="${VERSION#v}"
rm -rf dist && mkdir -p dist
for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}"; arch="${target#*/}"
  ext=""; [ "$os" = windows ] && ext=".exe"
  out="dist/tersa-$os-$arch$ext"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$out" .
  echo "built $out"
done
cd dist
if command -v sha256sum >/dev/null 2>&1; then sha256sum tersa-* > SHA256SUMS; else shasum -a 256 tersa-* > SHA256SUMS; fi
echo "checksums in dist/SHA256SUMS"
