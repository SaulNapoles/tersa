#!/bin/sh
# tersa installer for macOS and Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/SaulNapoles/tersa/main/install.sh | sh
#
# Options (after `sh -s --` when piping, or directly when running the file):
#   --dry-run          show what would change in your agents' settings
#   --agent NAMES      only these agents, separated by commas (default: the ones found)
#   --wrap             Claude Code: also shorten long tests and builds that fail
#   --no-hook          don't install the hook
#   --mcp              also register the MCP server (optional)
#   --allow-readonly   let Claude use show/outline without asking
# Environment: TERSA_VERSION (default latest), TERSA_INSTALL_DIR (default ~/.local/bin)
set -eu

REPO="SaulNapoles/tersa"
VERSION="${TERSA_VERSION:-latest}"
DEST="${TERSA_INSTALL_DIR:-$HOME/.local/bin}"

case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo "tersa: unsupported system $(uname -s). On Windows use install.ps1." >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "tersa: unsupported CPU $(uname -m)" >&2; exit 1 ;;
esac
asset="tersa-$os-$arch"

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# Only a copy of the repository has a build of its own. When piped, $0 is the
# shell, and the current folder can have a dist of someone else.
here=""
case "$0" in
  *install.sh) here="$(cd "$(dirname "$0")" && pwd)" ;;
esac
if [ -n "$here" ] && [ -f "$here/dist/$asset" ]; then
  echo "Using local build $here/dist/$asset"
  cp "$here/dist/$asset" "$tmp/tersa"
  sums="$here/dist/SHA256SUMS"
else
  if [ "$VERSION" = latest ]; then base="https://github.com/$REPO/releases/latest/download"; else base="https://github.com/$REPO/releases/download/$VERSION"; fi
  echo "Downloading $asset ($VERSION)…"
  curl -fsSL "$base/$asset" -o "$tmp/tersa"
  curl -fsSL "$base/SHA256SUMS" -o "$tmp/SHA256SUMS"
  sums="$tmp/SHA256SUMS"
fi
want="$(grep " $asset\$" "$sums" | cut -d' ' -f1)"
if [ -z "$want" ] || [ "$want" != "$(sha256 "$tmp/tersa")" ]; then
  echo "tersa: $asset doesn't match its checksum in SHA256SUMS, or has none; not installing." >&2
  exit 1
fi

mkdir -p "$DEST"
mv "$tmp/tersa" "$DEST/tersa"
chmod 755 "$DEST/tersa"
# macOS flags downloaded files; clear the flag on this binary only.
[ "$os" = darwin ] && xattr -d com.apple.quarantine "$DEST/tersa" 2>/dev/null || true
echo "Installed $("$DEST/tersa" version) to $DEST/tersa"

case ":$PATH:" in
  *":$DEST:"*) ;;
  *) echo "Note: add $DEST to your PATH, for example: echo 'export PATH=\"$DEST:\$PATH\"' >> ~/.zshrc" ;;
esac

"$DEST/tersa" install "$@"
