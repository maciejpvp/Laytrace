#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")" && pwd)
cd "$root"

work=$(mktemp -d)
output_tmp=
trap 'rm -rf "$work"; if [[ -n "$output_tmp" ]]; then rm -f "$output_tmp"; fi' EXIT

# Give this snapshot its own build directory so existing release assets stay in dist.
printf 'dist: %s\n' "$(jq -n --arg path "$work/dist" '$path')" > "$work/goreleaser.yaml"
cat .goreleaser.yaml >> "$work/goreleaser.yaml"

npm ci --prefix vscode
goreleaser release --config "$work/goreleaser.yaml" --snapshot --skip=sbom,nfpm,aur
bash scripts/release/package-vscode.sh "$work/dist"

version=$(jq -er .version "$work/dist/metadata.json")
package="laytrace_$version.vsix"
mkdir -p dist
if [[ -d "dist/$package" ]]; then
    printf 'Cannot replace directory %s\n' "$root/dist/$package" >&2
    exit 1
fi
output_tmp=$(mktemp "dist/.laytrace-vsix.XXXXXX")
cp "$work/dist/$package" "$output_tmp"
mv -f "$output_tmp" "dist/$package"
printf '\nBuilt %s\n' "$root/dist/$package"
