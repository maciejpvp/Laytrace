#!/usr/bin/env bash
set -euo pipefail

version=$1
arch=$2
assets=$(realpath "$3")
root=$(pwd)
old=0.1.0
work=$(mktemp -d)
keys=$(mktemp -d)
offline="$keys/offline"
export GNUPGHOME="$keys/online"
mkdir -m 700 "$offline" "$GNUPGHOME"
trap 'gpgconf --kill all; gpgconf --homedir "$offline" --kill all; rm -rf "$work" "$keys"' EXIT
chmod 755 "$work"
mkdir "$work/baseline" "$work/repos"
cp "$root/docs/examples/image-pipeline.preview.json" "$work/preview.json"
cp "$root/scripts/release/"{smoke,container-test}.sh "$work/"
cp "$assets"/laytrace-bin.* "$work/"
(cd "$assets" && sha256sum -c release-manifest.sha256)
if [[ -n ${BASELINE_ASSETS:-} ]]; then
  cp "$BASELINE_ASSETS"/laytrace_0.1.0_* "$work/baseline/"
else
  gh release download "v$old" -R maciejpvp/Laytrace -D "$work/baseline" -p 'laytrace_0.1.0_*'
fi
(cd "$work/baseline" && sha256sum -c "laytrace_${old}_checksums.txt")
cp "$assets/laytrace_${version}_linux_$arch.tar.gz" "$work/"
gpg --homedir "$offline" --batch --passphrase '' --quick-generate-key 'Laytrace test repository' rsa3072 cert 1d
SIGNING_FINGERPRINT=$(gpg --homedir "$offline" --batch --with-colons --list-secret-keys |
  awk -F: '$1=="fpr" && !seen++ { print $10 }')
export SIGNING_FINGERPRINT
gpg --homedir "$offline" --batch --pinentry-mode loopback --passphrase '' \
  --quick-add-key "$SIGNING_FINGERPRINT" rsa3072 sign 1d
gpg --homedir "$offline" --batch --export-secret-subkeys "$SIGNING_FINGERPRINT" | gpg --batch --import
(
  cd "$work/repos"
  for channel in apt rpm; do
    bash "$root/scripts/release/index-linux.sh" "$channel" "$work/baseline" "$old"
    bash "$root/scripts/release/index-linux.sh" "$channel" "$assets" "$version"
  done
)

for target in debian:12 debian:13 ubuntu:22.04 ubuntu:24.04 ubuntu:26.04 fedora:44; do
  echo "::group::$target ($arch)"
  docker run --rm --platform "linux/$arch" --network none -v "$work:/release:ro" "$target" \
    bash /release/container-test.sh "${target%:*}" "$arch" "$version"
  echo '::endgroup::'
done
if [[ $arch == amd64 ]]; then
  docker run --rm --platform linux/amd64 --network none -v "$work:/release:ro" archlinux:base-devel \
    bash /release/container-test.sh arch "$arch" "$version"
fi
