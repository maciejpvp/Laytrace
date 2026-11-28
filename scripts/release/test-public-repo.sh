#!/usr/bin/env bash
set -euo pipefail

channel=$1
version=$2
: "${SIGNING_FINGERPRINT:?Missing expected signing fingerprint}"
base=https://maciejpvp.github.io/laytrace-packages
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
chmod 755 "$work"
cp scripts/release/smoke.sh docs/examples/image-pipeline.preview.json "$work/"

if [[ $channel == apt ]]; then
  curl -fsSL "$base/apt/laytrace.gpg" -o "$work/laytrace.gpg"
  key="$work/laytrace.gpg"
  image=debian:13
else
  curl -fsSL "$base/rpm/laytrace.asc" -o "$work/laytrace.asc"
  curl -fsSL "$base/rpm/laytrace.repo" -o "$work/laytrace.repo"
  key="$work/laytrace.asc"
  image=fedora:44
fi
mkdir -m 700 "$work/gnupg"
fingerprint=$(gpg --homedir "$work/gnupg" --batch --with-colons --show-keys "$key" |
  awk -F: '$1=="pub" {primary=1} $1=="fpr" && primary {print $10; primary=0}')
[[ $fingerprint == "$SIGNING_FINGERPRINT" ]]
docker run --rm -v "$work:/probe:ro" "$image" bash -euc '
if [[ $1 == apt ]]; then
  apt-get update -qq
  apt-get install -y ca-certificates
  rm -f /etc/apt/sources.list.d/*
  printf "%s\n" "deb [signed-by=/probe/laytrace.gpg] $3/apt stable main" > /etc/apt/sources.list
  apt-get update
  apt-get install -y laytrace
else
  cp /probe/laytrace.repo /etc/yum.repos.d/
  sed -i "s|^gpgkey=.*|gpgkey=file:///probe/laytrace.asc|" /etc/yum.repos.d/laytrace.repo
  dnf -y --repo=laytrace install laytrace
fi
bash /probe/smoke.sh "$2" /probe/image-pipeline.preview.json
' bash "$channel" "$version" "$base"
