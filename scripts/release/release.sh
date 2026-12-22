#!/usr/bin/env bash
# Builds a release on this machine and uploads it to GitHub as a draft. Nothing is built on
# GitHub. The tag is created when you press Publish on the draft.
#
#   scripts/release/release.sh 1.2.3            build, test and upload the draft
#   IMAGE=1 scripts/release/release.sh 1.2.3    also build and push the Docker image
#                                               (after `docker login ghcr.io`)
#   DRY_RUN=1 scripts/release/release.sh 1.2.3  build and test only
#
# Needs Go, Node, zip and an authenticated gh. NOTES=file.md sets the release notes.
set -euo pipefail
cd "$(dirname "$0")/../.."

VERSION="${1:?usage: scripts/release/release.sh 1.2.3}"
VERSION="${VERSION#v}"
TAG="v$VERSION"
REPO="${REPO:-Kidyoh/Tailbee}"
COMMIT="$(git rev-parse HEAD)"

die() { echo "release: $*" >&2; exit 1; }
[ -z "$(git status --porcelain)" ] || die "commit your changes first: a release must match a commit"

make web
VERSION="$VERSION" scripts/release/package.sh

# The archive for this machine must unpack, match its checksum and know its version.
(cd dist && if command -v sha256sum >/dev/null; then sha256sum -c checksums.txt; else shasum -a 256 -c checksums.txt; fi)
name="tailbee_${VERSION}_$(go env GOOS)_$(go env GOARCH)"
try="$(mktemp -d)"
tar -xzf "dist/$name.tar.gz" -C "$try"
got="$("$try/$name/tailbee" version)"
rm -r "$try"
case "$got" in *"$TAG"*) echo "release: $got" ;; *) die "the binary says '$got', not $TAG" ;; esac

[ -z "${DRY_RUN:-}" ] || exit 0

if [ -n "${IMAGE:-}" ]; then
  image="ghcr.io/$(echo "$REPO" | tr '[:upper:]' '[:lower:]')"
  docker buildx build --platform linux/amd64,linux/arm64 -f deploy/Dockerfile --build-arg VERSION="$TAG" \
    -t "$image:$VERSION" -t "$image:${VERSION%.*}" -t "$image:latest" --push .
fi

gh api "repos/$REPO/commits/$COMMIT" --silent || die "push this commit first"
if gh api "repos/$REPO/releases?per_page=100" --jq '.[].tag_name' | grep -qx "$TAG"; then
  die "a release or draft for $TAG already exists"
fi
args=(-f tag_name="$TAG" -f target_commitish="$COMMIT" -f name="Tailbee $VERSION" -F draft=true)
if [ -n "${NOTES:-}" ]; then args+=(-F body=@"$NOTES"); else args+=(-F generate_release_notes=true); fi
out="$(gh api "repos/$REPO/releases" "${args[@]}" --jq '"\(.id) \(.html_url)"')"
id="${out%% *}"
for f in dist/*.tar.gz dist/*.zip dist/checksums.txt; do
  echo "uploading $(basename "$f")"
  gh api -X POST "https://uploads.github.com/repos/$REPO/releases/$id/assets?name=$(basename "$f")" \
    -H 'Content-Type: application/octet-stream' --input "$f" --silent
done
echo "release: draft ready, publish it at ${out#* }"
