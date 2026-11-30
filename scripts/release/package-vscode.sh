#!/usr/bin/env bash
set -euo pipefail

dist=$(realpath "$1")
version=$(jq -er .version "$dist/metadata.json")
root=$(cd "$(dirname "$0")/../.." && pwd)
vsce="$root/vscode/node_modules/.bin/vsce"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export SOURCE_DATE_EPOCH
SOURCE_DATE_EPOCH=$(git -C "$root" log -1 --format=%ct)

mkdir -p "$work/bin" "$work/skills/cost-estimate/"{references,scripts}
cp "$root/vscode/"{package.json,README.md,extension.js,project.js,report.js} "$work/"
cp -R "$root/vscode/media" "$work/"
cp "$root/docs/images/demo-flow.png" "$work/media/sample-report.png"
cp "$root/docs/images/demo-flow-light.png" "$work/media/sample-report-light.png"
(cd "$root" && go run ./site/render site/demo.graph.json) > "$work/media/sample.html"
frontend="$root/internal/render/frontend"
cp "$frontend/dist/"{viewer.css,viewer.js,licenses.md} "$frontend/SHADCN-LICENSE.md" "$work/media/"
cp "$frontend/src/assets/brand/"{lockup-dark.svg,lockup-light.svg} "$work/media/"
cp "$frontend/src/assets/brand/apple-touch-icon.png" "$work/media/icon.png"
cp "$root/LICENSE" "$work/"
cp "$root/skills/cost-estimate/SKILL.md" "$work/skills/cost-estimate/"
cp "$root/skills/cost-estimate/references/"*.md "$work/skills/cost-estimate/references/"
cp "$root/skills/cost-estimate/scripts/context.py" "$work/skills/cost-estimate/scripts/"
cd "$work"
node -e 'const fs = require("node:fs"); const p = require("./package.json"); p.version = process.argv[1]; fs.writeFileSync("package.json", JSON.stringify(p, null, 2) + "\n");' "${version%%-*}"

for os in darwin linux windows; do
  platform=$os
  binary=laytrace
  if [[ $os == windows ]]; then platform=win32; binary=laytrace.exe; fi
  for arch in amd64 arm64; do
    target_arch=$arch
    if [[ $arch == amd64 ]]; then target_arch=x64; fi
    target="$work/bin/$platform-$target_arch"
    mkdir -p "$target"
    if [[ $os == windows ]]; then
      unzip -p "$dist/laytrace_${version}_${os}_$arch.zip" "$binary" > "$target/$binary"
    else
      tar -xOf "$dist/laytrace_${version}_${os}_$arch.tar.gz" "$binary" > "$target/$binary"
    fi
    chmod 755 "$target/$binary"
  done
done
set -- package --no-dependencies --out "$dist/laytrace_$version.vsix"
if [[ $version == *-* ]]; then set -- "$@" --pre-release; fi
"$vsce" "$@"
