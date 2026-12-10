# Releasing Laytrace

A pushed `vMAJOR.MINOR.PATCH` tag on a commit reachable from `origin/main` selects a stable release. Tags such as `v0.2.0-rc.1` publish GitHub pre-releases only. Build metadata suffixes such as `+build.1` are excluded to keep package version ordering consistent. Branch pushes, pull requests, and manual workflow runs produce development snapshots without publishing. Source builds report `dev`, and packaged builds report their version, full commit, and commit timestamp with `laytrace --version`.

GoReleaser OSS builds the embedded viewer using the locked npm dependencies, cross-compiles six static Go builds, and generates archives, native packages, SHA-256 checksums, AUR definitions, SPDX SBOMs, and release notes. Separate jobs install and exercise the artifacts. GitHub Releases exposes the six CLI archives, one universal VS Code installer, `release-support.tar.gz`, and `release-manifest.sha256`. The support archive contains the native packages, package recipes, GoReleaser checksums, and SBOMs. A privileged job attests the public manifest, uploads to a GitHub draft, checks GitHub’s stored digests, and publishes it. Each stable distribution job verifies the support archive against the attested manifest and extracts the files it needs. The distribution jobs can run again without recompiling.

The packaged CLI renders saved inputs with no provider tooling. Live previews and automatic browser opening use their existing provider CLIs and OS browser utilities.

The release workflow bundles all six CLI executables in one VS Code package and includes it in the attested manifest. The Linux AMD64 job installs that package in VS Code, picks a JSON rules file for a local Terraform preview, and verifies filtering and inspection in the report. To build the package locally, run `npm ci --prefix vscode` and `bash scripts/release/package-vscode.sh dist` after GoReleaser. The VSIX filename retains the full CLI version. The extension manifest uses the numeric version, so reinstalling a snapshot or pre-release with the same numeric version may require uninstalling the current VSIX first.

The existing [Homebrew tap](https://github.com/maciejpvp/homebrew-tap) and [GitHub Releases](https://github.com/maciejpvp/Laytrace/releases) are live. GitHub Pages is configured on the separate [package repository](https://github.com/maciejpvp/laytrace-packages). AUR publication is paused while account registration is unavailable. Homebrew keeps the existing binary formula to support `brew upgrade` from v0.1.0 on macOS and Linux. The formula comes from the release checksums. macOS builds are ad hoc signed and verified with `codesign`. There is no Developer ID or notarization for direct downloads. The Homebrew workflow uses the standard formula installation without changing quarantine settings. See [GoReleaser’s cask guidance](https://goreleaser.com/customization/publish/homebrew_casks/) and the [Homebrew Formula Cookbook](https://docs.brew.sh/Formula-Cookbook).

## One-time setup

Use [Laytrace’s GitHub environments](https://github.com/maciejpvp/Laytrace/settings/environments). The `release-homebrew`, `release-aur`, `release-apt` and `release-rpm` environments already allow only tags matching `v*`. Use the [repository rules settings](https://github.com/maciejpvp/Laytrace/settings/rules) to restrict creation, updates, and deletion of `v*` tags to release maintainers. Workflow defaults stay read-only.

| Environment | Secret or variable | Purpose |
| --- | --- | --- |
| `release-homebrew` | Secret `DEPLOY_KEY` | SSH key with write access to the tap only |
| `release-aur` | Secret `DEPLOY_KEY` | SSH key on the AUR maintainer account |
| `release-aur` | Variable `AUR_USERNAME` | Expected package maintainer |
| `release-apt`, `release-rpm` | Secret `DEPLOY_KEY` | SSH key with write access to `maciejpvp/laytrace-packages` only |
| `release-apt`, `release-rpm` | Secret `REPOSITORY_GPG_KEY_B64` | Base64 export of the GPG signing subkey for that channel |
| `release-apt`, `release-rpm` | Variable `SIGNING_FINGERPRINT` | Full fingerprint of the channel’s signing certificate |

### Homebrew

Create a dedicated key and register the public half on the [tap’s deploy-key settings](https://github.com/maciejpvp/homebrew-tap/settings/keys) with **Allow write access**. With admin access, the CLI can perform both steps.

```bash
umask 077
ssh-keygen -t ed25519 -N '' -f ./laytrace-homebrew.key -C 'Laytrace release tap'
gh repo deploy-key add ./laytrace-homebrew.key.pub --allow-write --title 'Laytrace release tap' -R maciejpvp/homebrew-tap
gh secret set DEPLOY_KEY --env release-homebrew -R maciejpvp/Laytrace < ./laytrace-homebrew.key
```

### AUR (paused)

To resume when registration is available, follow the steps below, then add `aur` back to the distribution matrix and pass `vars.AUR_USERNAME` as the `AUR_USERNAME` environment variable in the publishing step.

The AUR RPC returned no `laytrace-bin` entry during initial setup. Check again before claiming it. Follow the [AUR submission guidelines](https://wiki.archlinux.org/title/AUR_submission_guidelines), including the package search, SSH setup, and package naming rules. Use [AUR registration](https://aur.archlinux.org/register) and [My Account](https://aur.archlinux.org/accounts) to register the public SSH key on the account that will own the package. If the package already belongs to another account, resolve ownership with AUR maintainers before proceeding. The workflow checks current ownership and never force-pushes.

```bash
umask 077
ssh-keygen -t ed25519 -N '' -f ./laytrace-aur.key -C 'Laytrace release AUR'
# Add laytrace-aur.key.pub to the AUR account.
ssh -o UserKnownHostsFile="$PWD/scripts/release/aur-known-hosts" -o StrictHostKeyChecking=yes \
  -o IdentitiesOnly=yes -i ./laytrace-aur.key aur@aur.archlinux.org help
read -r aur_login
gh variable set AUR_USERNAME --env release-aur -R maciejpvp/Laytrace --body "$aur_login"
gh secret set DEPLOY_KEY --env release-aur -R maciejpvp/Laytrace < ./laytrace-aur.key
```

The [Arch infrastructure team’s published fingerprint](https://lists.archlinux.org/archives/list/arch-dev-public%40lists.archlinux.org/thread/VE2VUB2R3S2NY4DTOLL2PHAQ756SV3Z5/) pins the SSH host. Verify independently before updating the checked-in host key. The first valid push registers the package. The job sends `PKGBUILD` and `.SRCINFO` only. Both Linux architectures use GitHub release archives and SHA-256 checks. Arch Linux itself is x86-64. The AArch64 entry is for compatible Arch Linux ARM systems.

### APT and DNF

[Package Pages settings](https://github.com/maciejpvp/laytrace-packages/settings/pages) use the separate repository's [GitHub Actions workflow](https://github.com/maciejpvp/laytrace-packages/blob/main/.github/workflows/pages.yml). An SSH push to its `main` branch triggers the Pages deployment. DNF uses this signed repository. To replace the existing repository-scoped key, use these commands.

```bash
umask 077
ssh-keygen -t ed25519 -N '' -f ./laytrace-packages.key -C 'Laytrace package repositories'
gh repo deploy-key add ./laytrace-packages.key.pub --allow-write --title 'Laytrace package repositories' -R maciejpvp/laytrace-packages
for channel in apt rpm; do
  gh secret set DEPLOY_KEY --env "release-$channel" -R maciejpvp/Laytrace < ./laytrace-packages.key
done
```

Repeat with `channel=apt` and `channel=rpm`. Create the GPG home on an encrypted offline volume. Set `GNUPGHOME` to its absolute path before running these commands. Only the signing subkey goes into GitHub Secrets. The offline volume protects the primary and signing key at rest.

```bash
channel=apt
uid="Laytrace $channel repository <maciejpvp@users.noreply.github.com>"
test -d "${GNUPGHOME:?Set the encrypted offline GPG home}"
chmod 700 "$GNUPGHOME"
gpg --batch --pinentry-mode loopback --passphrase '' --quick-generate-key "$uid" rsa3072 cert 3y
fingerprint=$(gpg --with-colons --list-secret-keys "$uid" | awk -F: '$1=="fpr" && !seen++ {print $10}')
gpg --batch --pinentry-mode loopback --passphrase '' --quick-add-key "$fingerprint" rsa3072 sign 1y
gpg --batch --export-secret-subkeys "$fingerprint" | base64 | tr -d '\n' |
  gh secret set REPOSITORY_GPG_KEY_B64 --env "release-$channel" -R maciejpvp/Laytrace
gh variable set SIGNING_FINGERPRINT --env "release-$channel" -R maciejpvp/Laytrace --body "$fingerprint"
```

Production key fingerprints:

| Channel | Primary fingerprint |
| --- | --- |
| APT | `A8BE8C2CD72689E3B970EA7B38CB2FFAEAECEC4A` |
| DNF | `BE2A13D3991333654333E4CC99CF20BB8DC618EF` |

The maintainer's initial encrypted backups and revocation certificates are in `Documents/Laytrace-release/signing.*` on the machine that provisioned them. The `keychain-service` file identifies the local macOS Keychain entry. To recover a primary key into a private offline GPG home, run from that backup directory:

```bash
channel=apt
backup_password=$(security find-generic-password -s "$(cat keychain-service)" -a maciejpvp -w)
openssl enc -d -aes-256-cbc -pbkdf2 -iter 600000 -pass fd:3 \
  -in "$channel.gpg.enc" 3<<<"$backup_password" | gpg --import
unset backup_password
```

Back up the offline primary certificate and its revocation certificate from `openpgp-revocs.d` to encrypted offline storage. Remove temporary secret exports after setup. Publish the primary fingerprint through an independently trusted channel such as the project README before asking users to install the key.

## Validate and release

Run [Release and package validation](https://github.com/maciejpvp/Laytrace/actions/workflows/release.yml) manually on `main` for a dry run. Locally, use the Go version in `go.mod`, Node 22, GoReleaser OSS 2.20.3, Syft 1.57.2, Python 3, and jq.

```bash
goreleaser check
goreleaser release --snapshot --clean
npm ci --prefix vscode
bash scripts/release/package-vscode.sh dist
work=$(mktemp -d)
bash scripts/release/stage.sh dist "$work/assets"
bash scripts/release/public-assets.sh "$work/assets" "$work/public-assets"
go test ./...
go vet ./...
npm test --prefix internal/render/frontend
```

On Ubuntu with Docker, `apt-utils`, `createrepo-c`, `rpm`, and `gnupg`, run `bash scripts/release/test-linux.sh VERSION amd64 "$work/assets"` or use `arm64` on an ARM runner. On a clean Homebrew installation, run `bash scripts/release/test-brew.sh VERSION arm64 "$work/assets"` or use `amd64` on Intel. The fixture exercises rendering with embedded JavaScript, CSS, and licenses. An authenticated `gh` download or `BASELINE_ASSETS` supplies the v0.1.0 upgrade baseline.

After a green run on the merged commit and one-time setup, choose the next version and release only that tag.

```bash
git switch main
git pull --ff-only
git tag -a v0.1.1 -m 'Laytrace v0.1.1'
git push origin refs/tags/v0.1.1
```

Check the release digest and build provenance locally.

```bash
gh release download v0.1.1 -R maciejpvp/Laytrace
gh attestation verify release-manifest.sha256 -R maciejpvp/Laytrace \
  --signer-workflow maciejpvp/Laytrace/.github/workflows/release.yml --source-ref refs/tags/v0.1.1
sha256sum -c release-manifest.sha256
```

### Verify public repositories

Use fresh machines and compare the repository key fingerprints with the published values before trusting them. APT and DNF exercise their normal upgrade mechanisms after setup.

```bash
# Ubuntu and Debian, amd64 and arm64
curl -fSLo laytrace.gpg https://maciejpvp.github.io/laytrace-packages/apt/laytrace.gpg
gpg --show-keys --with-fingerprint laytrace.gpg
sudo install -Dm644 laytrace.gpg /etc/apt/keyrings/laytrace.gpg
echo 'deb [signed-by=/etc/apt/keyrings/laytrace.gpg] https://maciejpvp.github.io/laytrace-packages/apt stable main' |
  sudo tee /etc/apt/sources.list.d/laytrace.list
sudo apt update
sudo apt install laytrace
sudo apt upgrade laytrace
sudo apt remove laytrace
```

```bash
# Fedora, x86_64 and aarch64
curl -fSLo laytrace.asc https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.asc
gpg --show-keys --with-fingerprint laytrace.asc
curl -fSLo laytrace.repo https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.repo
sudo install -Dm644 laytrace.asc /etc/pki/rpm-gpg/RPM-GPG-KEY-laytrace
sed -i 's|^gpgkey=.*|gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-laytrace|' laytrace.repo
sudo install -Dm644 laytrace.repo /etc/yum.repos.d/laytrace.repo
sudo dnf install laytrace
sudo dnf upgrade laytrace
sudo dnf remove laytrace
```

```bash
# Arch Linux
yay -S laytrace-bin  # or paru -S laytrace-bin
yay -Syu           # or paru -Syu
sudo pacman -R laytrace-bin
```

## Failure recovery and maintenance

- To rerun one failed publishing job, open the run, select that job, then **Re-run job**. The CLI equivalent is `gh run rerun RUN_ID --job JOB_ID -R maciejpvp/Laytrace`. Distribution downloads verified release assets and leaves successful channels alone. GitHub release retries resume draft uploads and stop on conflicting bytes.
- For a Pages failure, check the [package repository Actions](https://github.com/maciejpvp/laytrace-packages/actions), deployment source, deploy key access, and runner logs. A release job compares the live version and verifies signed metadata. Downloading only the `.deb` or `.rpm` bypasses the repository test. Standalone RPM assets have GitHub SHA-256 and provenance. The RPM repository adds RPM signatures alongside signed repository metadata.
- For AUR, inspect the RPC maintainer, pinned host key, SSH login, and AUR packaging checks. For Homebrew, inspect the [tap formula](https://github.com/maciejpvp/homebrew-tap/blob/main/Formula/laytrace.rb) and the published archive checksum.
- Fix an invalid public release with a higher patch version. Leave published tags and assets immutable. Warn affected users and identify affected versions in the new release notes. If a draft has conflicting assets, examine its digests before correcting it in GitHub. Removing compromised packages or publishing a revocation requires an explicit maintainer decision.
- Rotate the tap and AUR SSH keys by registering a new public key, updating the environment secret, validating access, and removing the old public key. Rotate the package repository SSH key the same way, update both environments, and validate a Pages deployment before revoking the old key. Revoke compromised credentials immediately.
- Rotate signing subkeys before expiry using the offline primary, update environment secrets, and distribute refreshed public keys before the new signatures go live. If a signing key is compromised, revoke it with the offline key and publish the revocation and replacement fingerprint through the project site and release notes. APT users must refresh their keyring. RPM and DNF users must refresh the trusted package and metadata keys. Keep trusted old RPM keys available for retained packages, unless revoked.
- APT and RPM retain previous packages and checksum-addressed indexes for clients with cached metadata. The package repository Git history retains previous signed release metadata. Monitor the GitHub Pages size and build quotas as packages accumulate. Archive older versions before pruning and keep manual downloads available through GitHub Releases.
