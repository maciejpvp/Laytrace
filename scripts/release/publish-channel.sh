#!/usr/bin/env bash
set -euo pipefail

channel=$1
tag=$2
version=${tag#v}
repo=maciejpvp/Laytrace
base=https://maciejpvp.github.io/laytrace-packages
[[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]
if [[ $(gh release view -R "$repo" --json tagName --jq .tagName) != "$tag" ]]; then
  echo "::error::Only the current stable release may update production package channels."
  exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
chmod 700 "$work"
mkdir "$work/assets"
case "$channel" in
  homebrew) patterns=(-p laytrace.rb) ;;
  aur) patterns=(-p 'laytrace-bin.*') ;;
  apt) patterns=(-p '*.deb') ;;
  rpm) patterns=(-p '*.rpm') ;;
  *) exit 2 ;;
esac
gh release download "$tag" -R "$repo" -D "$work/assets" -p release-manifest.sha256 "${patterns[@]}"
manifest="$work/assets/release-manifest.sha256"
gh attestation verify "$manifest" --repo "$repo" --signer-workflow "$repo/.github/workflows/release.yml" \
  --source-ref "refs/tags/$tag" --source-digest "$(git rev-parse HEAD)"
(
  cd "$work/assets"
  sha256sum -c --ignore-missing release-manifest.sha256
)

for file in "$work/assets"/*; do
  [[ $file == "$manifest" ]] && continue
  awk -v name="${file##*/}" '$2 == name { found = 1 } END { exit !found }' "$manifest"
done

if [[ $channel == aur ]]; then
  : "${AUR_USERNAME:?Set the owner of laytrace-bin}"
  curl --fail --silent --show-error --get --data-urlencode 'arg[]=laytrace-bin' \
    https://aur.archlinux.org/rpc/v5/info > "$work/aur.json"
  jq -e --arg user "$AUR_USERNAME" '.type == "multiinfo" and
    (.resultcount == 0 or (.resultcount == 1 and .results[0].Maintainer == $user))' "$work/aur.json"
  cp scripts/release/aur-known-hosts "$work/known_hosts"
  remote=ssh://aur@aur.archlinux.org/laytrace-bin.git
  branch=master
elif [[ $channel == homebrew ]]; then
  curl --fail --silent --show-error https://api.github.com/meta |
    jq -er '.ssh_keys[] | "github.com " + .' > "$work/known_hosts"
  branch=main
  remote=git@github.com:maciejpvp/homebrew-tap.git
else
  : "${PACKAGES_TOKEN:?Missing scoped token for the package Pages repository}"
  cat > "$work/askpass" <<'ASKPASS'
#!/bin/sh
printf '%s\n' "$PACKAGES_TOKEN"
ASKPASS
  chmod 700 "$work/askpass"
  export GIT_ASKPASS="$work/askpass" GIT_TERMINAL_PROMPT=0
  branch=main
  remote=https://x-access-token@github.com/maciejpvp/laytrace-packages.git
fi
if [[ $channel == aur || $channel == homebrew ]]; then
  : "${DEPLOY_KEY:?Missing channel SSH deployment key}"
  printf '%s\n' "$DEPLOY_KEY" > "$work/deploy"
  unset DEPLOY_KEY
  chmod 600 "$work/deploy"
  export GIT_SSH_COMMAND="ssh -o BatchMode=yes -o IdentitiesOnly=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile=$work/known_hosts -i $work/deploy"
fi
git -c init.defaultBranch="$branch" clone "$remote" "$work/repo"
git -C "$work/repo" config user.name 'Laytrace release'
git -C "$work/repo" config user.email '98886787+maciejpvp@users.noreply.github.com'
case "$channel" in
  homebrew)
    ruby -c "$work/assets/laytrace.rb"
    mkdir -p "$work/repo/Formula"
    cp "$work/assets/laytrace.rb" "$work/repo/Formula/laytrace.rb"
    ;;
  aur)
    cp "$work/assets/laytrace-bin.PKGBUILD" "$work/repo/PKGBUILD"
    cp "$work/assets/laytrace-bin.SRCINFO" "$work/repo/.SRCINFO"
    ;;
  apt|rpm)
    : "${REPOSITORY_GPG_KEY_B64:?Missing GPG signing key}"
    export GNUPGHOME="$work/gnupg"
    mkdir -m 700 "$GNUPGHOME"
    printf '%s' "$REPOSITORY_GPG_KEY_B64" | base64 --decode | gpg --batch --import
    unset REPOSITORY_GPG_KEY_B64
    index=$(realpath scripts/release/index-linux.sh)
    remote_state="$work/repo/$channel/published-version"
    if [[ ! -f $remote_state || $(cat "$remote_state") != "$version" ]]; then
      (cd "$work/repo" && bash "$index" "$channel" "$work/assets" "$version")
      printf '%s\n' "$version" > "$remote_state"
    fi
    ;;
esac

git -C "$work/repo" add --all
if ! git -C "$work/repo" diff --cached --quiet; then
  git -C "$work/repo" commit -m "Update $channel to $tag"
  for attempt in 1 2 3; do
    [[ $(gh release view -R "$repo" --json tagName --jq .tagName) == "$tag" ]]
    if git -C "$work/repo" push origin "HEAD:refs/heads/$branch"; then break; fi
    [[ $attempt -lt 3 ]]
    git -C "$work/repo" pull --rebase origin "$branch"
  done
fi

case "$channel" in
  homebrew) url=https://raw.githubusercontent.com/maciejpvp/homebrew-tap/main/Formula/laytrace.rb; path=Formula/laytrace.rb ;;
  aur)
    for attempt in {1..20}; do
      if curl --fail --silent --get --data-urlencode 'arg[]=laytrace-bin' https://aur.archlinux.org/rpc/v5/info |
        jq -e --arg version "$version-1" --arg user "$AUR_USERNAME" \
        '.resultcount == 1 and .results[0].Maintainer == $user and .results[0].Version == $version'; then
        echo "- AUR: $tag ([laytrace-bin](https://aur.archlinux.org/packages/laytrace-bin))" >> "$GITHUB_STEP_SUMMARY"
        exit 0
      fi
      sleep 10
    done
    exit 1
    ;;
  apt|rpm) url="$base/$channel/published-version"; path="$channel/published-version" ;;
esac
verify_metadata() {
  case "$channel" in
    apt)
      curl -fsSL "$base/apt/dists/stable/InRelease" -o "$work/InRelease" &&
        cmp "$work/InRelease" "$work/repo/apt/dists/stable/InRelease" &&
        gpgv --keyring "$work/repo/apt/laytrace.gpg" "$work/InRelease"
      ;;
    rpm)
      for arch in aarch64 x86_64; do
        curl -fsSL "$base/rpm/$arch/repodata/repomd.xml" -o "$work/repomd.xml" &&
          curl -fsSL "$base/rpm/$arch/repodata/repomd.xml.asc" -o "$work/repomd.xml.asc" &&
          cmp "$work/repomd.xml" "$work/repo/rpm/$arch/repodata/repomd.xml" &&
          gpg --batch --verify "$work/repomd.xml.asc" "$work/repomd.xml" || return 1
      done
      ;;
  esac
}
for attempt in {1..30}; do
  if curl --fail --silent --location "$url" -o "$work/public" &&
    cmp -s "$work/public" "$work/repo/$path" && verify_metadata; then
    echo "- $channel: $tag ([$channel]($url))" >> "$GITHUB_STEP_SUMMARY"
    exit 0
  fi
  sleep 10
done
echo "::error::$url did not serve $tag within five minutes."
exit 1
