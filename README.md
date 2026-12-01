# Laytrace

See what a Pulumi, AWS CDK, or Terraform change will affect before you deploy. Laytrace turns previews and saved infrastructure data into an interactive HTML report with a searchable diagram, a change summary, and resource details. Save or share the report as a single file that opens offline.

[Try the live demo](https://maciejpvp.github.io/Laytrace/demo.html) · [Install Laytrace](#install) · [Generate your first report](#generate-your-first-report)

## Install

| Platform | Install |
| --- | --- |
| macOS or Linux with Homebrew | `brew install maciejpvp/tap/laytrace` |
| Ubuntu or Debian | [Add the signed APT repository](docs/INSTALL.md#ubuntu-and-debian--apt), then run `sudo apt install laytrace`. |
| Fedora | [Add the signed DNF repository](docs/INSTALL.md#fedora--dnf), then run `sudo dnf install laytrace`. |
| Windows or other Linux distributions | [Download a release archive](https://github.com/maciejpvp/Laytrace/releases/latest) and put the extracted executable on your `PATH`. |

Prebuilt releases are available for x86-64 and ARM64. See the [installation guide](docs/INSTALL.md) for upgrades, removal, and source builds.

### VS Code

Download the universal `.vsix` from [Laytrace releases](https://github.com/maciejpvp/Laytrace/releases) and choose **Install from VSIX…** in the VS Code Extensions menu. The same file supports macOS, Windows, and Linux on x64 and ARM64. Click **Laytrace** in the status bar to choose a project and generate a report. The extension saves `laytrace.html` and opens the interactive report in a VS Code tab. It includes Laytrace and uses your local [Pulumi, AWS CDK, or Terraform tools and project credentials](docs/USAGE.md#preview-planned-changes).

## Generate your first report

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

<a href="https://maciejpvp.github.io/Laytrace/demo.html">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/images/demo-flow-light.png">
    <img src="docs/images/demo-flow.png" alt="Interactive Laytrace demo showing planned changes and a Lambda resource inspector">
  </picture>
</a>

## Estimate AWS costs

Add `--costs` to a preview or a render command to see estimated costs per service and workflow. Use **Compare** when the preview includes both states.

```bash
laytrace preview --provider=aws-cdk --costs
```

[Cost estimates and workload assumptions](docs/USAGE.md#estimate-aws-costs)

## Use Laytrace with a coding agent

Add the [agent guide](AGENT_GUIDE.md) to your IaC project's `AGENTS.md` so your agent can generate and query reports. See the [usage guide](docs/USAGE.md#use-laytrace-with-a-coding-agent) for examples.

[Project site](https://maciejpvp.github.io/Laytrace/) · [Usage guide](docs/USAGE.md) · [MIT License](LICENSE)
