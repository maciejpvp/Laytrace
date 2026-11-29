#!/usr/bin/env bash
set -euo pipefail

dist=$1
out=$2
version=$(jq -er .version "$dist/metadata.json")
mkdir "$out"
cp "$dist"/laytrace_*.{tar.gz,zip,deb,rpm,txt,spdx.json} "$dist"/laytrace-viewer.spdx.json "$out/"
for platform in darwin linux win32; do
  for arch in x64 arm64; do
    cp "$dist/laytrace_${version}_$platform-$arch.vsix" "$out/"
  done
done
cp "$dist/aur/laytrace-bin.pkgbuild" "$out/laytrace-bin.PKGBUILD"
# The release archives already contain stripped binaries.
printf '\noptions=(!strip !debug)\n' >> "$out/laytrace-bin.PKGBUILD"
awk '/^pkgname = / { print "\toptions = !strip\n\toptions = !debug\n" } { print }' \
  "$dist/aur/laytrace-bin.srcinfo" > "$out/laytrace-bin.SRCINFO"
python3 scripts/release/brew-formula.py "$version" "$out/laytrace_${version}_checksums.txt" \
  "https://github.com/maciejpvp/Laytrace/releases/download/v$version" > "$out/laytrace.rb"
(
  cd "$out"
  shasum -a 256 -c "laytrace_${version}_checksums.txt"
  tar -czf release-support.tar.gz -- *.deb *.rpm *.spdx.json *_checksums.txt laytrace.rb laytrace-bin.PKGBUILD laytrace-bin.SRCINFO
  shasum -a 256 -- * > release-manifest.tmp
  mv release-manifest.tmp release-manifest.sha256
)
