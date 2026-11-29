#!/usr/bin/env bash
set -euo pipefail

assets=$1
out=$2
(cd "$assets" && shasum -a 256 -c release-manifest.sha256)
mkdir "$out"
cp "$assets"/*.{tar.gz,zip,vsix} "$out/"
(cd "$out" && shasum -a 256 -- * > release-manifest.sha256)
