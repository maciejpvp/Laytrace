# Laytrace

Laytrace is a VS Code extension for reviewing Pulumi, AWS CDK, and Terraform changes before you deploy. Generate a report in your editor, browse planned changes, and follow service connections in an interactive diagram. Each report is a standalone HTML file you can share and open offline.

[Install in VS Code](https://marketplace.visualstudio.com/items?itemName=maciejpvp.laytrace-iac) · [Try the interactive demo](https://maciejpvp.github.io/Laytrace/demo.html) · [Use the standalone CLI](#standalone-cli)

![Laytrace in VS Code generates a Terraform report, scrolls and collapses the change list, then pans the graph and inspects an EventBridge connection](docs/images/vscode-demo.gif)

## Install

Install **Laytrace — Infrastructure Diagrams** from the [Visual Studio Marketplace](https://marketplace.visualstudio.com/items?itemName=maciejpvp.laytrace-iac). For a manual install, download the universal `.vsix` from [Laytrace releases](https://github.com/maciejpvp/Laytrace/releases) and choose **Install from VSIX…** in the VS Code Extensions menu. The extension includes Laytrace for macOS, Windows, and Linux on x64 and ARM64.

## Generate your first report

1. Open a trusted local workspace with your IaC project.
2. Click **Laytrace** in the status bar and select your project folder. Use your usual [provider tools and project credentials](docs/USAGE.md#preview-planned-changes).
3. Click **Generate report**. Laytrace previews changes, saves `laytrace.html`, and opens it in a **Laytrace Report** editor tab.

To try an example offline, run **Laytrace: Open Sample Report** from the Command Palette.

To flag changes such as an S3 bucket enabling full backup, create a JSON rule
file and select it under **Report options → Change rules file**.
[Write change rules](docs/USAGE.md#highlight-changes-to-resource-fields)

## Standalone CLI

Install the `laytrace` executable to generate reports directly from your terminal.

| Platform | Install |
| --- | --- |
| macOS or Linux with Homebrew | `brew install maciejpvp/tap/laytrace` |
| Ubuntu or Debian | [Add the signed APT repository](docs/INSTALL.md#ubuntu-and-debian--apt), then run `sudo apt install laytrace`. |
| Fedora | [Add the signed DNF repository](docs/INSTALL.md#fedora--dnf), then run `sudo dnf install laytrace`. |
| Windows or other Linux distributions | [Download a release archive](https://github.com/maciejpvp/Laytrace/releases/latest) and put the extracted executable on your `PATH`. |

Prebuilt releases are available for x86-64 and ARM64. See the [installation guide](docs/INSTALL.md) for upgrades, removal, and source builds.

### Preview from the terminal

Open your IaC project directory and run the command for your provider with your usual project credentials.

**Pulumi**

```bash
laytrace preview --provider=pulumi
```

**AWS CDK**

```bash
laytrace preview --provider=aws-cdk
```

**Terraform**

```bash
laytrace preview --provider=terraform
```

Laytrace writes `laytrace.html` and opens it in your browser. The preview runs without deploying resources. Add `--no-open` to save the report without opening a browser.

### Render saved infrastructure data

Render a Pulumi stack export, a saved Pulumi preview, a synthesized CDK template, or a saved Terraform plan JSON locally with `laytrace render`. Try it with the bundled sample without configuring AWS or installing an IaC CLI.

```bash
curl -fsSLo preview.json https://raw.githubusercontent.com/maciejpvp/Laytrace/main/docs/examples/image-pipeline.preview.json
laytrace render --provider=pulumi --input preview.json --output report.html
```

Open `report.html` in your browser. See examples for CDK and Terraform and instructions for combining inputs in the [usage guide](docs/USAGE.md#render-saved-infrastructure-data).

## Explore the demo

Open a resource or connection to inspect its details. Use **Flow** to follow events and invocations, and **Infrastructure** to see the resource inventory and deployment dependencies.

[Open the interactive report in your browser](https://maciejpvp.github.io/Laytrace/demo.html)

## Estimate AWS costs

Select **Include AWS cost estimates** in VS Code to see estimated costs per service and workflow. In the CLI, add `--costs` to a preview or render command. Use **Compare** when the preview includes both states.

```bash
laytrace preview --provider=aws-cdk --costs
```

[Cost estimates and workload assumptions](docs/USAGE.md#estimate-aws-costs)

## Use Laytrace with a coding agent

Add the [agent guide](AGENT_GUIDE.md) to your IaC project's `AGENTS.md` so your agent can generate and query reports. See the [usage guide](docs/USAGE.md#use-laytrace-with-a-coding-agent) for examples.

[Project site](https://maciejpvp.github.io/Laytrace/) · [Usage guide](docs/USAGE.md) · [MIT License](LICENSE)
