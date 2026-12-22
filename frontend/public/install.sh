#!/bin/sh
# Tailbee installer: downloads the latest release for this machine, verifies its SHA-256
# checksum and installs the binary.
#
#   curl -fsSL https://raw.githubusercontent.com/kidyoh/tailbee/main/frontend/public/install.sh | sh
#
# Options (environment variables):
#   TAILBEE_VERSION       install this version instead of the latest (e.g. 1.2.3)
#   TAILBEE_INSTALL_DIR   where to put the binary (default /usr/local/bin, or ~/.local/bin
#                        when that is not writable)
#   TAILBEE_RELEASES_URL  download from this mirror instead of GitHub Releases
#                        (it serves latest.txt and v<version>/<archive>)
set -eu

REPO="kidyoh/tailbee"
RELEASES_URL="${TAILBEE_RELEASES_URL:-}"
RELEASES_URL="${RELEASES_URL%/}"

say() { printf '\033[1;35mtailbee\033[0m %s\n' "$*"; }
die() { printf '\033[1;31merror\033[0m %s\n' "$*" >&2; exit 1; }

fetch() {
  if command -v curl >/dev/null 2>&1; then curl -fsSL "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then wget -qO "$2" "$1"
  else die "need curl or wget"; fi
}

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) die "unsupported OS $(uname -s); on Windows download the .zip from https://github.com/$REPO/releases/latest" ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) die "unsupported architecture $(uname -m)" ;;
esac

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

version="${TAILBEE_VERSION:-}"
if [ -z "$version" ]; then
  if [ -n "$RELEASES_URL" ]; then
    fetch "$RELEASES_URL/latest.txt" "$tmp/latest.txt" || die "cannot reach $RELEASES_URL"
    version="$(tr -d ' \r\n' <"$tmp/latest.txt")"
  else
    fetch "https://api.github.com/repos/$REPO/releases/latest" "$tmp/latest.json" || die "cannot reach GitHub to find the latest release"
    version="$(sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' "$tmp/latest.json" | head -n 1)"
    [ -n "$version" ] || die "no release found on github.com/$REPO"
  fi
fi
version="${version#v}"
file="tailbee_${version}_${os}_${arch}.tar.gz"
base="${RELEASES_URL:-https://github.com/$REPO/releases/download}/v$version"
say "installing v$version for $os/$arch"

fetch "$base/$file" "$tmp/$file" || die "download failed: $base/$file"
fetch "$base/checksums.txt" "$tmp/checksums.txt" || die "checksums download failed"

want="$(grep " $file\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
[ -n "$want" ] || die "no checksum for $file"
if command -v sha256sum >/dev/null 2>&1; then got="$(sha256sum "$tmp/$file" | cut -d' ' -f1)"
else got="$(shasum -a 256 "$tmp/$file" | cut -d' ' -f1)"; fi
[ "$want" = "$got" ] || die "checksum mismatch for $file"
say "checksum verified"

tar -xzf "$tmp/$file" -C "$tmp"
dir="${TAILBEE_INSTALL_DIR:-}"
if [ -z "$dir" ]; then
  if [ -w /usr/local/bin ]; then dir=/usr/local/bin; else dir="$HOME/.local/bin"; fi
fi
mkdir -p "$dir"
install -m 0755 "$tmp/tailbee_${version}_${os}_${arch}/tailbee" "$dir/tailbee" 2>/dev/null ||
  cp "$tmp/tailbee_${version}_${os}_${arch}/tailbee" "$dir/tailbee"
chmod 0755 "$dir/tailbee"

say "installed $dir/tailbee"
case ":$PATH:" in *":$dir:"*) ;; *) say "add $dir to your PATH" ;; esac
cat <<MSG

  See your logs:  tailbee run npm run dev    (any command; no Docker, no setup)
  Everything:     tailbee                    (Docker, PM2 and your apps in one page)
  On a server:    sudo tailbee setup         (admin, domain, HTTPS, service: guided)
  Try the demo:   TAILBEE_DEMO=1 tailbee
  Add a host:     Hosts → Add host in the UI gives the one-line command

MSG
