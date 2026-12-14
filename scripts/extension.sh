#!/bin/sh
# Packs the browser extension (extension/) as
# build/anchor-extension-<version>.zip, with that version in its manifest.
# GoReleaser runs it before a release and attaches the zip to the GitHub
# Release (.goreleaser.yaml). The same zip is for Chrome, Edge and Firefox.
#
#   scripts/extension.sh 0.9.0
set -eu
version=${1:?usage: scripts/extension.sh <version>}
version=${version#v}
# Browsers take only numbers and dots: 1.2.0-rc.1 is packed as 1.2.0.
version=${version%%-*}
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp -R "$root/extension/." "$work/"
sed "s/\"version\": \"[^\"]*\"/\"version\": \"$version\"/" "$root/extension/manifest.json" >"$work/manifest.json"
mkdir -p "$root/build"
out="$root/build/anchor-extension-$version.zip"
rm -f "$out"
(cd "$work" && zip -qrX "$out" .)
echo "$out"
