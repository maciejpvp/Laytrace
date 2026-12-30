# Install Laytrace

[README](../README.md) · **INSTALL** · [USAGE](USAGE.md) · [AGENT_GUIDE](../AGENT_GUIDE.md)

Use the VS Code extension to generate and read reports in your editor. Use the standalone CLI to generate reports from a terminal, CI job, or coding agent. The extension includes its own Laytrace binary.

For application diagrams, [paste the one-time setup prompt into Codex or Claude Code](guides/diagrams.md#ask-your-agent-to-set-up-laytrace-once). It covers both the CLI and the **laytrace-diagram** skill.

## Let your agent install it

Copy this prompt into your coding agent. It installs the CLI in the environment where the agent runs commands.

```text
Install the Laytrace CLI in the environment where you run commands for this
project. Follow the official installation guide.
https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md

Check whether `laytrace --version` or `Laytrace --version` already works. If it
does, reuse that installation. Otherwise, detect the operating system and CPU
architecture and use the matching package manager or verified release archive.

Verify the version, then run the sample render and query in a temporary directory.
https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#try-the-cli-with-sample-data

Report the installed version and whether the sample produced HTML and JSON.
If anything blocks installation or verification, tell me what needs my action.
```

To give agents working in your repo a lasting Laytrace workflow, copy the [AGENT_GUIDE Markdown](https://raw.githubusercontent.com/maciejpvp/Laytrace/main/AGENT_GUIDE.md) into your root `AGENTS.md`. Append it if that file already has instructions.

## VS Code

1. In VS Code 1.85 or later, open the **Extensions** view, search for `@id:maciejpvp.laytrace-iac`, and click **Install**. [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=maciejpvp.laytrace-iac)
2. In the Command Palette, run **Laytrace: Open Sample Report**. The report opens in an editor tab and you can explore the diagram without a configured IaC project.
3. To review your own infrastructure, open a trusted local project and select **Laytrace** in the status bar. [Generate a report for your project](USAGE.md#preview-planned-changes)

For a manual install, download the universal `.vsix` from [GitHub Releases](https://github.com/maciejpvp/Laytrace/releases/latest). In the Extensions view menu, choose **Install from VSIX…** and select the file. The extension bundles binaries for macOS, Linux, and Windows on x86-64 and ARM64. Use the Extensions view to update or uninstall it. If you installed from a VSIX, you can update by installing a newer VSIX.

## Standalone CLI

| Your system | Install with |
| --- | --- |
| macOS or Linux with Homebrew | [Homebrew](#macos-and-linux--homebrew) |
| Ubuntu or Debian | [APT](#ubuntu-and-debian--apt) |
| Fedora | [DNF](#fedora--dnf) |
| Windows or another Linux distribution | [Release archive](#manual-installation--github-releases) |

If a package repository is unavailable, use a release archive. After installing, run `laytrace --version`. A version line confirms the CLI can start. [Generate your first report from sample data](USAGE.md#try-the-cli-with-sample-data)

### macOS and Linux · Homebrew

Use an existing Homebrew installation on x86-64 or ARM64. [Laytrace Homebrew tap](https://github.com/maciejpvp/homebrew-tap)

```bash
brew install maciejpvp/tap/laytrace
laytrace --version
```

### Ubuntu and Debian · APT

On AMD64 or ARM64, use a terminal with `curl`, `gpg`, and `sudo` available. Download and inspect the signing key.

```bash
curl -fSLo laytrace.gpg https://maciejpvp.github.io/laytrace-packages/apt/laytrace.gpg
gpg --show-keys --with-fingerprint laytrace.gpg
```

If the fingerprint matches `A8BE8C2CD72689E3B970EA7B38CB2FFAEAECEC4A`, add the repository and install the package.

```bash
sudo install -Dm644 laytrace.gpg /etc/apt/keyrings/laytrace.gpg
echo 'deb [signed-by=/etc/apt/keyrings/laytrace.gpg] https://maciejpvp.github.io/laytrace-packages/apt stable main' |
  sudo tee /etc/apt/sources.list.d/laytrace.list
sudo apt update
sudo apt install laytrace
laytrace --version
```

### Fedora · DNF

On x86-64 or AArch64, use a terminal with `curl`, `gpg`, and `sudo` available. Download and inspect the signing key.

```bash
curl -fSLo laytrace.asc https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.asc
gpg --show-keys --with-fingerprint laytrace.asc
```

If the fingerprint matches `BE2A13D3991333654333E4CC99CF20BB8DC618EF`, add the repository and install the package.

```bash
curl -fSLo laytrace.repo https://maciejpvp.github.io/laytrace-packages/rpm/laytrace.repo
sudo install -Dm644 laytrace.asc /etc/pki/rpm-gpg/RPM-GPG-KEY-laytrace
sed -i 's|^gpgkey=.*|gpgkey=file:///etc/pki/rpm-gpg/RPM-GPG-KEY-laytrace|' laytrace.repo
sudo install -Dm644 laytrace.repo /etc/yum.repos.d/laytrace.repo
sudo dnf install laytrace
laytrace --version
```

### Manual installation · GitHub Releases

1. Download the CLI archive for your operating system and CPU, plus `release-manifest.sha256`. Choose `amd64` for Intel or AMD x86-64, or `arm64` for Apple Silicon and other ARM64 systems. Windows uses `.zip`, while macOS and Linux use `.tar.gz`. [Latest GitHub release](https://github.com/maciejpvp/Laytrace/releases/latest)
2. Verify the archive before extracting it. In PowerShell, run `Get-FileHash .\ARCHIVE.zip -Algorithm SHA256`. On macOS or Linux, run `shasum -a 256 ARCHIVE.tar.gz` or `sha256sum ARCHIVE.tar.gz` if available. Replace `ARCHIVE` with the downloaded file's basename and compare the hash with its entry in the manifest.
3. Extract the archive. Move `laytrace` or `laytrace.exe` to a directory on your `PATH`. On Windows you can add the folder to your user `Path` in **Edit environment variables for your account**. On macOS or Linux you can use `~/.local/bin` and add it to your shell's `PATH` if needed.
4. Open a new terminal and run `laytrace --version`. If the command is missing, check that `PATH` includes the directory containing the executable. From the extracted directory you can also run `.\laytrace.exe --version` in PowerShell or `./laytrace --version` on macOS and Linux.

Use the Linux archive on Arch Linux while publication of `laytrace-bin` to the AUR is paused. For native Linux packages downloaded with the release, find the `.deb` and `.rpm` files inside `release-support.tar.gz`. Verify the bundle first, then pass the extracted package's path to `sudo apt install` or `sudo dnf install`.

## Browser for PNG export

Only `laytrace snapshot` needs a local Chromium-compatible executable. Install a current Chrome or Chromium using your normal application installer or OS package manager. On macOS you can also use Brave. On Windows Edge is supported. Run as a regular user with the browser sandbox enabled.

Set `LAYTRACE_BROWSER` to an executable path to choose the browser explicitly. Otherwise Laytrace checks common commands on `PATH` (including `chromium`, `google-chrome`, `chrome`, `msedge` and `brave-browser`), macOS applications and the driver's platform defaults, including standard Chrome and Edge locations on Windows. The CLI does not download a browser.

```sh
export LAYTRACE_BROWSER="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
laytrace diagram docs/examples/desktop.json -o notes.html
laytrace snapshot notes.html -o notes.png
```

Run the example from the checkout. Creating [offline diagram HTML](USAGE.md#application-diagrams) works without installing a browser.

## Update or uninstall the CLI

| Installation method | Update | Uninstall |
| --- | --- | --- |
| Homebrew | `brew upgrade maciejpvp/tap/laytrace` | `brew uninstall maciejpvp/tap/laytrace` |
| APT | `sudo apt update && sudo apt install --only-upgrade laytrace` | `sudo apt remove laytrace` |
| DNF | `sudo dnf upgrade laytrace` | `sudo dnf remove laytrace` |
| Release archive | Download and verify the new archive, then replace the executable. | Delete the executable. |
| Source build | Update the checkout and rerun the installer. | Delete `Laytrace` from the directory selected during installation. |

## Build from source

On macOS or Linux, install Go 1.27.4 or later and Node.js 22.12 or later with npm. Make sure `go`, `node`, and `npm` are available on `PATH`.

```bash
git clone https://github.com/maciejpvp/Laytrace.git
cd Laytrace
./install.sh
```

Choose a destination and any optional agent skills in the wizard. The default destination is `~/.local/bin` unless `LAYTRACE_BIN_DIR` is set. Verify with `Laytrace --version`. If needed, use the installed path printed by the script or add its directory to `PATH`. The source installer names the binary `Laytrace`, so use that spelling when following the usage examples.

For unattended installation, run `./install.sh --yes`. Pass `--dir DIRECTORY` to choose a destination. To install skills at the same time, pass `--skills codex`, `--skills claude`, or `--skills all`.

## Install agent skills

For diagrams, [ask your agent to set up the skill](guides/diagrams.md#ask-your-agent-to-set-up-laytrace-once). To install all bundled skills from a Laytrace checkout, run the following command.

```sh
./scripts/install-skills.sh
```

The script installs the bundled skills for Codex and Claude Code under `~/.agents/skills` and `~/.claude/skills`. Pass `codex` or `claude` to select one client, or `--dir DIRECTORY` to choose a custom or project-local destination. Use `--dry-run` to see what the script would install. If an existing skill conflicts, `--replace` backs it up and prints its backup path. Rerun the script after updating your checkout to update the skills. [Use Laytrace with a coding agent](USAGE.md#use-laytrace-with-a-coding-agent)

For a manual installation, extract the full [diagram skill package](https://maciejpvp.github.io/Laytrace/skills/laytrace-diagram.tar.gz) into the client's skills directory so the schema stays with the instructions.

Start a fresh session to discover it. Try [a desktop or workflow prompt](../skills/laytrace-diagram/example-prompt.md).

### Verify diagram support

Check `laytrace snapshot --help` for `--view` and run `laytrace knowledge --help`. Keep both JSON schemas and `references/knowledge.md` with the installed diagram skill. Use the same release of the CLI, embedded viewer and skill. To roll back, restore the previous matching release and keep v2 definitions for a compatible reader. Existing HTML keeps its embedded viewer. Regenerate from JSON to update it.
