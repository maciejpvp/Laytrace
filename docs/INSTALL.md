# Install Laytrace

## macOS and Linux · Homebrew

The [Laytrace tap](https://github.com/maciejpvp/homebrew-tap) supports Apple Silicon, Intel Macs, and Linux on x86-64 and ARM64.

```bash
brew install maciejpvp/tap/laytrace
brew upgrade maciejpvp/tap/laytrace
brew uninstall maciejpvp/tap/laytrace
```

## Ubuntu and Debian · APT

The [signed APT repository](https://maciejpvp.github.io/laytrace-packages/apt/dists/stable/InRelease) supports AMD64 and ARM64. Download its public key and check that the fingerprint is `A8BE8C2CD72689E3B970EA7B38CB2FFAEAECEC4A`.

```bash
curl -fSLo laytrace.gpg https://maciejpvp.github.io/laytrace-packages/apt/laytrace.gpg
gpg --show-keys --with-fingerprint laytrace.gpg
```

After checking the fingerprint, add the repository and install.

```bash
sudo install -Dm644 laytrace.gpg /etc/apt/keyrings/laytrace.gpg
echo 'deb [signed-by=/etc/apt/keyrings/laytrace.gpg] https://maciejpvp.github.io/laytrace-packages/apt stable main' |
  sudo tee /etc/apt/sources.list.d/laytrace.list
sudo apt update
sudo apt install laytrace
```

Run `sudo apt update && sudo apt install --only-upgrade laytrace` to update or `sudo apt remove laytrace` to remove. To install a standalone download from [GitHub Releases](https://github.com/maciejpvp/Laytrace/releases/latest), pass the downloaded `.deb` path to `sudo apt install`.

## Fedora · DNF

The [signed DNF repository](https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.repo) supports x86-64 and AArch64. Download its public key and check that the fingerprint is `BE2A13D3991333654333E4CC99CF20BB8DC618EF`.

```bash
curl -fSLo laytrace.asc https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.asc
gpg --show-keys --with-fingerprint laytrace.asc
```

After checking the fingerprint, add the repository and install.

```bash
curl -fSLo laytrace.repo https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.repo
sudo install -Dm644 laytrace.asc /etc/pki/rpm-gpg/RPM-GPG-KEY-laytrace
sed -i 's|^gpgkey=.*|gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-laytrace|' laytrace.repo
sudo install -Dm644 laytrace.repo /etc/yum.repos.d/laytrace.repo
sudo dnf install laytrace
```

Run `sudo dnf upgrade laytrace` to update or `sudo dnf remove laytrace` to remove. To install a standalone download from [GitHub Releases](https://github.com/maciejpvp/Laytrace/releases/latest), verify its checksum and pass the downloaded `.rpm` path to `sudo dnf install`.

## Arch Linux · AUR

The `laytrace-bin` AUR publication is paused while new account registration is unavailable. Use a Linux archive in the meantime.

## Manual installation · GitHub Releases

[Download archives and SHA-256 checksums](https://github.com/maciejpvp/Laytrace/releases/latest) for Linux, macOS, or Windows on x86-64 and ARM64. Verify the SHA-256 checksum, extract the archive, and put `laytrace` or `laytrace.exe` in a directory on your `PATH`. Replace the executable to upgrade or delete it to uninstall.

## Build from source

Build from source on macOS or Linux with Go 1.27.4 or later, Node.js 22.12 or later, and npm.

```bash
git clone https://github.com/maciejpvp/Laytrace.git
cd Laytrace
./install.sh
```

Use the arrow keys to choose a destination and optional agent skills. The default destination is `~/.local/bin` or the directory in `LAYTRACE_BIN_DIR`. The source installer names the executable `Laytrace`. Use that capitalization in the examples below if you installed from source. Run the installer again after updating your checkout.

For CI or unattended installation, run `./install.sh --yes`. Use `--dir DIRECTORY` to override the destination and `--skills codex`, `--skills claude`, or `--skills all` to also install skills.

## Install agent skills

From the Laytrace checkout, install all bundled skills for Codex and Claude Code:

```sh
./scripts/install-skills.sh
```

The script copies the full skill directories to `~/.agents/skills` and `~/.claude/skills`. Rerun it after updating the checkout. Use `codex` or `claude` to select one client, `--dir DIRECTORY` for a custom or project-local destination, and `--dry-run` to preview the install. The script prints backup paths for replaced skills. If a conflicting skill blocks installation, `--replace` backs it up before replacing it. Use `--help` for all options.
