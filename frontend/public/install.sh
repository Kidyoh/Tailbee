#!/bin/sh
# Koozle installer: downloads the latest release for this machine, verifies its SHA-256
# checksum and installs the binary.
#
#   curl -fsSL https://koozle.dev/install.sh | sh
#
# Options (environment variables):
#   KOOZLE_VERSION       install this version instead of the latest (e.g. 1.2.3)
#   KOOZLE_INSTALL_DIR   where to put the binary (default /usr/local/bin, or ~/.local/bin
#                        when that is not writable)
#   KOOZLE_RELEASES_URL  release mirror (default https://releases.koozle.dev)
set -eu

RELEASES_URL="${KOOZLE_RELEASES_URL:-https://releases.koozle.dev}"
RELEASES_URL="${RELEASES_URL%/}"

say() { printf '\033[1;35mkoozle\033[0m %s\n' "$*"; }
die() { printf '\033[1;31merror\033[0m %s\n' "$*" >&2; exit 1; }

fetch() {
  if command -v curl >/dev/null 2>&1; then curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then wget -qO "$2" "$1"
  else die "need curl or wget"; fi
}

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported OS $(uname -s); on Windows download the .zip from $RELEASES_URL" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) die "unsupported architecture $(uname -m)" ;;
esac

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

version="${KOOZLE_VERSION:-}"
if [ -z "$version" ]; then
  fetch "$RELEASES_URL/latest.txt" "$tmp/latest.txt" || die "cannot reach $RELEASES_URL"
  version="$(tr -d ' \r\n' <"$tmp/latest.txt")"
fi
version="${version#v}"
file="koozle_${version}_${os}_${arch}.tar.gz"
say "installing v$version for $os/$arch"

fetch "$RELEASES_URL/v$version/$file" "$tmp/$file" || die "download failed: $RELEASES_URL/v$version/$file"
fetch "$RELEASES_URL/v$version/checksums.txt" "$tmp/checksums.txt" || die "checksums download failed"

want="$(grep " $file\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
[ -n "$want" ] || die "no checksum for $file"
if command -v sha256sum >/dev/null 2>&1; then got="$(sha256sum "$tmp/$file" | cut -d' ' -f1)"
else got="$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)"; fi
[ "$want" = "$got" ] || die "checksum mismatch for $file"
say "checksum verified"

tar -xzf "$tmp/$file" -C "$tmp"
dir="${KOOZLE_INSTALL_DIR:-}"
if [ -z "$dir" ]; then
  if [ -w /usr/local/bin ]; then dir=/usr/local/bin; else dir="$HOME/.local/bin"; fi
fi
mkdir -p "$dir"
install -m 0755 "$tmp/koozle_${version}_${os}_${arch}/koozle" "$dir/koozle" 2>/dev/null ||
  cp "$tmp/koozle_${version}_${os}_${arch}/koozle" "$dir/koozle"
chmod 0755 "$dir/koozle"

say "installed $dir/koozle"
case ":$PATH:" in *":$dir:"*) ;; *) say "add $dir to your PATH" ;; esac
cat <<MSG

  Start it:     koozle                    (UI on http://localhost:7070)
  Try the demo: KOOZLE_DEMO=1 koozle
  First visit:  the one-time setup code is printed in the output.

MSG
