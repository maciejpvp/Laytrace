#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")" && pwd)
cd "$root"

# Resolve Syft before removing existing build artifacts.
if ! command -v syft >/dev/null; then
    syft_version=1.57.2
    target="$(go env GOHOSTOS)_$(go env GOHOSTARCH)"
    case "$target" in
        darwin_amd64) checksum=73c6100bc43fbcc1c99aed3428d859c6289c4076be7e296dde7e427324c15908 ;;
        darwin_arm64) checksum=38afbcc03a9d9afac2d7572432fd2c435e051e03930582ea90f4710ffb515224 ;;
        linux_amd64) checksum=ad92bd3ec1b94a3df01d4d0aec199afa9c42b72e86da436ff5f837914d32706b ;;
        linux_arm64) checksum=8efe605309c98798e1ee0cffdcf8c05ca26819b4cd44c0b03650f1e963e9bdb6 ;;
        *) printf 'Install Syft and add it to PATH for %s.\n' "$target" >&2; exit 1 ;;
    esac

    cache="$root/.cache/laytrace/syft_${syft_version}_$target"
    if [[ ! -x "$cache/syft" ]]; then
        mkdir -p "$cache"
        work=$(mktemp -d "$cache/download.XXXXXX")
        trap 'rm -rf -- "$work"' EXIT
        archive="syft_${syft_version}_$target.tar.gz"
        printf 'Downloading Syft %s for %s\n' "$syft_version" "$target"
        (
            cd "$work"
            curl -fsSL --retry 2 -o "$archive" "https://github.com/anchore/syft/releases/download/v$syft_version/$archive"
            printf '%s  %s\n' "$checksum" "$archive" | shasum -a 256 -c -
            tar -xzf "$archive" syft
        )
        mv -f "$work/syft" "$cache/syft"
    fi
    export PATH="$cache:$PATH"
fi

rm -rf -- dist
goreleaser check
goreleaser release --snapshot --clean
npm ci --prefix vscode
bash scripts/release/package-vscode.sh dist
bash scripts/release/stage.sh dist dist/release-assets
bash scripts/release/public-assets.sh dist/release-assets dist/public-assets

version=$(jq -er .version dist/metadata.json)
printf 'Snapshot %s\n' "$version" > dist/release-notes.md
printf '\nPackaged Laytrace %s in %s\n' "$version" "$root/dist"
