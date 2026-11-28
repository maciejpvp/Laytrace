#!/usr/bin/env bash
set -euo pipefail

platform=$1
arch=$2
version=$3
old=0.1.0
mkdir -p ~/.config/laytrace
echo keep > ~/.config/laytrace/user-data
case "$platform" in
  debian|ubuntu)
    mkdir -p /etc/apt/keyrings
    cp /release/repos/apt/laytrace.gpg /etc/apt/keyrings/
    rm -f /etc/apt/sources.list.d/*
    printf '%s\n' 'deb [signed-by=/etc/apt/keyrings/laytrace.gpg] file:/release/repos/apt stable main' > /etc/apt/sources.list
    apt-get update
    baseline=$(apt-cache madison laytrace | awk -F ' *\\| *' '$2 ~ /^0\.1\.0(-1)?$/ { print $2; exit }')
    apt-get install -y "laytrace=$baseline"
    apt-get upgrade -y
    dpkg-query -W -f='${Architecture}\n' laytrace | grep -Fx "$arch"
    ;;
  fedora)
    cp /release/repos/rpm/laytrace.repo /etc/yum.repos.d/laytrace.repo
    sed -i 's|https://maciejpvp.github.io/laytrace-packages|file:///release/repos|g' /etc/yum.repos.d/laytrace.repo
    dnf -y --repo=laytrace install "laytrace-$old"
    dnf -y --repo=laytrace upgrade laytrace
    rpm -q --qf '%{ARCH}\n' laytrace | grep -Fx "$(uname -m)"
    ;;
  arch)
    useradd -m builder
    for state in old new; do
      pkg=$(mktemp -d)
      chown builder:builder "$pkg"
      sed -E 's|::https://[^"]*/([^/"]+)"|::file:///release/\1"|' /release/laytrace-bin.PKGBUILD > "$pkg/PKGBUILD"
      if [[ $state == old ]]; then
        name="laytrace_${old}_linux_amd64.tar.gz"
        hash=$(awk -v name="$name" '$2 == name { print $1 }' /release/baseline/*checksums.txt)
        ln -s "/release/baseline/$name" "$pkg/$name"
        sed -i -E "s/^pkgver=.*/pkgver=$old/; s|file:///release/[^\"]*_linux_amd64.tar.gz|file://$pkg/$name|; s/^sha256sums_x86_64=.*/sha256sums_x86_64=('$hash')/" "$pkg/PKGBUILD"
      else
        normalize() { awk -F ' = ' '{ sub(/^[[:space:]]+/, ""); sub(/::[^ ]+/, ""); if (NF > 1) print }' | sort; }
        (cd "$pkg" && runuser -u builder -- makepkg --printsrcinfo) | normalize > "$pkg/generated"
        normalize < /release/laytrace-bin.SRCINFO > "$pkg/expected"
        diff -u "$pkg/expected" "$pkg/generated"
      fi
      chown -R builder:builder "$pkg"
      (cd "$pkg" && runuser -u builder -- makepkg --noconfirm)
      pacman -U --noconfirm "$pkg"/*.pkg.tar.zst
    done
    pacman -Qi laytrace-bin | grep -E '^Architecture +: x86_64$'
    ;;
esac

test "$(realpath "$(command -v laytrace)")" = /usr/bin/laytrace
bash /release/smoke.sh "$version" /release/preview.json
case "$platform" in
  debian|ubuntu) apt-get remove -y laytrace ;;
  fedora) dnf -y --repo=laytrace remove laytrace ;;
  arch) pacman -R --noconfirm laytrace-bin ;;
esac
test ! -e /usr/bin/laytrace
test "$(cat ~/.config/laytrace/user-data)" = keep
