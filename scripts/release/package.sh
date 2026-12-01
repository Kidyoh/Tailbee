#!/usr/bin/env bash
# Builds release archives for every platform plus checksums and a latest.json manifest.
#
#   VERSION=1.2.3 scripts/release/package.sh   (RELEASES_URL: a mirror instead of GitHub Releases)
#
# Output in dist/: tailbee_<v>_<os>_<arch>.tar.gz (zip on Windows), checksums.txt,
# latest.json and latest.txt. The web UI must already be built into internal/web/dist
# (`make web`).
set -euo pipefail

VERSION="${VERSION:?set VERSION, e.g. 1.2.3 (no leading v)}"
VERSION="${VERSION#v}"
RELEASES_URL="${RELEASES_URL:-https://github.com/kidyoh/tailbee/releases/download}"
RELEASES_URL="${RELEASES_URL%/}"
OUT="${OUT:-dist}"
TARGETS="${TARGETS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64}"

if [ ! -f internal/web/dist/index.html ]; then
  echo "internal/web/dist is empty; run 'make web' first" >&2
  exit 1
fi

rm -rf "$OUT"
mkdir -p "$OUT"
sha() { if command -v sha256sum >/dev/null; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }

assets=""
for target in $TARGETS; do
  os="${target%/*}"
  arch="${target#*/}"
  name="tailbee_${VERSION}_${os}_${arch}"
  stage="$OUT/$name"
  mkdir -p "$stage"
  bin="tailbee"
  [ "$os" = windows ] && bin="tailbee.exe"
  echo "building $name"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags="-s -w -X main.version=v${VERSION}" -o "$stage/$bin" ./cmd/hub
  cp README.md LICENSE* config.example.yaml "$stage/" 2>/dev/null || true
  if [ "$os" = windows ]; then
    file="$name.zip"
    (cd "$OUT" && zip -qr "$file" "$name")
  else
    file="$name.tar.gz"
    tar -C "$OUT" -czf "$OUT/$file" "$name"
  fi
  rm -rf "$stage"
  sum="$(sha "$OUT/$file")"
  size="$(wc -c <"$OUT/$file" | tr -d ' ')"
  echo "$sum  $file" >>"$OUT/checksums.txt"
  entry="{\"os\":\"$os\",\"arch\":\"$arch\",\"file\":\"$file\",\"url\":\"$RELEASES_URL/v$VERSION/$file\",\"sha256\":\"$sum\",\"size\":$size}"
  assets="${assets:+$assets,}$entry"
done

cat >"$OUT/latest.json" <<JSON
{
  "version": "$VERSION",
  "date": "$(date -u +%Y-%m-%d)",
  "notes": "https://github.com/kidyoh/tailbee/releases/tag/v$VERSION",
  "checksums": "$RELEASES_URL/v$VERSION/checksums.txt",
  "assets": [$assets]
}
JSON
echo "$VERSION" >"$OUT/latest.txt"
echo "done: $(ls "$OUT" | tr '\n' ' ')"
