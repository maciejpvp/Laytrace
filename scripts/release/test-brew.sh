#!/usr/bin/env bash
set -euo pipefail

version=$1
arch=$2
assets=$(realpath "$3")
root=$(pwd)
work=$(mktemp -d)
tap=laytrace-ci/test
formula=$tap/laytrace
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_INSTALL_CLEANUP=1
if brew list --versions laytrace | grep -q .; then
  echo 'Run the Homebrew upgrade test in a clean Homebrew installation.'
  exit 1
fi
cleanup() {
  brew uninstall --force "$formula" 2>/dev/null || true
  brew untap "$tap" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT

(cd "$assets" && shasum -a 256 -c release-manifest.sha256)
ruby -c "$assets/laytrace.rb"
mkdir -p "$work/old" "$work/tap/Formula"
if [[ -n ${BASELINE_ASSETS:-} ]]; then
  cp "$BASELINE_ASSETS"/laytrace_0.1.0_* "$work/old/"
else
  gh release download v0.1.0 -R maciejpvp/Laytrace -D "$work/old" -p 'laytrace_0.1.0_*'
fi
(cd "$work/old" && shasum -a 256 -c laytrace_0.1.0_checksums.txt)
python3 scripts/release/brew-formula.py 0.1.0 "$work/old/laytrace_0.1.0_checksums.txt" \
  "file://$work/old" > "$work/tap/Formula/laytrace.rb"
git -C "$work/tap" init -q
git -C "$work/tap" add Formula
git -C "$work/tap" -c user.name=CI -c user.email=ci@example.invalid commit -qm baseline
brew tap "$tap" "$work/tap"
brew install "$formula"
test -x "$(brew --prefix)/bin/laytrace"
brew list --versions "$formula" | grep -F '0.1.0'
printf '%s\n' keep > "$work/user-config"

local_formula="$(brew --repo "$tap")/Formula/laytrace.rb"
sed "s|https://github.com/maciejpvp/Laytrace/releases/download/v$version|file://$assets|" \
  "$assets/laytrace.rb" > "$local_formula"
brew upgrade "$formula"
brew test "$formula"
binary="$(brew --prefix)/bin/laytrace"
if [[ $arch == amd64 ]]; then file -L "$binary" | grep -F x86_64; else file -L "$binary" | grep -F arm64; fi
codesign --verify --strict "$binary"
bash "$root/scripts/release/smoke.sh" "$version" "$root/docs/examples/image-pipeline.preview.json" "$binary"
brew uninstall --force "$formula"
test ! -e "$binary"
test "$(cat "$work/user-config")" = keep
