#!/usr/bin/env bash
# Run in the distribution checkout. Inputs must already have passed SHA-256 verification.
set -euo pipefail

channel=$1
artifacts=$(realpath "$2")
version=$3
: "${SIGNING_FINGERPRINT:?Missing repository signing fingerprint}"
gpg_args=(--batch --yes --local-user "$SIGNING_FINGERPRINT" --digest-algo SHA256)

case "$channel" in
  apt)
    cd "$(mkdir -p apt && realpath apt)"
    for arch in amd64 arm64; do
      dir="dists/stable/main/binary-$arch"
      pool="pool/main/l/laytrace/$arch"
      mkdir -p "$pool" "$dir/by-hash/SHA256"
      source="$artifacts/laytrace_${version}_linux_$arch.deb"
      destination="$pool/${source##*/}"
      if [[ -e $destination ]]; then cmp "$source" "$destination"; else cp "$source" "$destination"; fi
      apt-ftparchive packages "$pool" > "$dir/Packages"
      gzip -n -c "$dir/Packages" > "$dir/Packages.gz"
      for index in "$dir/Packages" "$dir/Packages.gz"; do
        hash=$(sha256sum "$index")
        cp "$index" "$dir/by-hash/SHA256/${hash%% *}"
      done
    done
    rm -f dists/stable/{Release,InRelease,Release.gpg}
    apt-ftparchive \
      -o APT::FTPArchive::Release::Origin=Laytrace \
      -o APT::FTPArchive::Release::Label=Laytrace \
      -o APT::FTPArchive::Release::Suite=stable \
      -o APT::FTPArchive::Release::Codename=stable \
      -o APT::FTPArchive::Release::Architectures='amd64 arm64' \
      -o APT::FTPArchive::Release::Components=main \
      -o APT::FTPArchive::Release::Acquire-By-Hash=yes \
      release dists/stable > Release
    mv Release dists/stable/
    gpg "${gpg_args[@]}" --clearsign -o dists/stable/InRelease dists/stable/Release
    gpg "${gpg_args[@]}" --armor --detach-sign -o dists/stable/Release.gpg dists/stable/Release
    gpg --batch --export "$SIGNING_FINGERPRINT" > laytrace.gpg
    test -s laytrace.gpg
    ;;
  rpm)
    mkdir -p rpm
    gpg --batch --armor --export "$SIGNING_FINGERPRINT" > rpm/laytrace.asc
    test -s rpm/laytrace.asc
    for target in amd64:x86_64 arm64:aarch64; do
      dir="rpm/${target#*:}"
      mkdir -p "$dir"
      source="$artifacts/laytrace_${version}_linux_${target%:*}.rpm"
      destination="$dir/${source##*/}"
      hash=$(sha256sum "$source")
      if [[ -e $destination ]]; then
        [[ $(cat "$destination.sha256-upstream") == "${hash%% *}" ]]
      else
        cp "$source" "$destination"
        rpmsign --define "_gpg_name $SIGNING_FINGERPRINT" \
          --define "_gpg_path $GNUPGHOME" --define "__gpg $(command -v gpg)" \
          --define '_gpg_digest_algo SHA256' --addsign "$destination"
        printf '%s\n' "${hash%% *}" > "$destination.sha256-upstream"
      fi
      createrepo_c --update --retain-old-md 1 "$dir"
      gpg "${gpg_args[@]}" --armor --detach-sign -o "$dir/repodata/repomd.xml.asc" "$dir/repodata/repomd.xml"
    done
    cat > rpm/laytrace.repo <<'REPO'
[laytrace]
name=Laytrace
baseurl=https://maciejpvp.github.io/laytrace-packages/rpm/$basearch/
enabled=1
gpgcheck=1
repo_gpgcheck=1
gpgkey=https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.asc
REPO
    ;;
  *) exit 2 ;;
esac
