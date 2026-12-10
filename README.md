# Laytrace — Infrastructure diagrams for Terraform, Pulumi, and AWS CDK

**README** · [INSTALL](docs/INSTALL.md) · [USAGE](docs/USAGE.md) · [AGENT_GUIDE](AGENT_GUIDE.md)

Laytrace turns Infrastructure as Code (IaC) plans into interactive diagrams and change reports. Review what Terraform, Pulumi, or AWS CDK will create, update, replace, or delete before you deploy. Follow event flows and infrastructure dependencies, inspect changes by resource, and estimate AWS costs when you need them.

[Open the interactive demo](https://maciejpvp.github.io/Laytrace/demo.html) · [Install in VS Code](docs/INSTALL.md#vs-code) · [Install the CLI](docs/INSTALL.md#standalone-cli) · [Let your agent install it](docs/INSTALL.md#let-your-agent-install-it)

## Generate your first report

In **VS Code**, open a trusted workspace containing your IaC project. Select **Laytrace** in the status bar, choose the project folder, and click **Generate report**. To explore the extension before setting up a project, run **Laytrace: Open Sample Report** from the Command Palette.

### Standalone CLI

From your configured project directory, run the command for your provider.

| Project | Command |
| --- | --- |
| Terraform | `laytrace preview --provider=terraform` |
| Pulumi | `laytrace preview --provider=pulumi` |
| AWS CDK | `laytrace preview --provider=aws-cdk` |

Laytrace writes `laytrace.html` and opens it in your browser. The preview uses your project's normal tools and credentials without deploying infrastructure. For setup details or a sample you can run without cloud credentials, follow the [usage guide](docs/USAGE.md).

![Laytrace in VS Code showing a Terraform change report and an EventBridge connection in the interactive diagram](docs/images/vscode-demo.gif)

## What you can do with a report

- **Review a deployment plan.** Scan planned changes and open individual resources to inspect what changes and which connections Laytrace found.
- **Explore the architecture.** Use **Flow** to follow events and invocations, and **Infrastructure** to browse resources and deployment dependencies. Share the standalone HTML file with anyone who needs to review it offline.
- **Estimate AWS costs.** Compare available before-and-after estimates using your expected traffic. [AWS cost guide](docs/USAGE.md#estimate-aws-costs)
- **Give a coding agent structured results.** Generate HTML and graph JSON in one run so the agent can query changes and link you to the report. Copy the guide into your repo's `AGENTS.md` for repeat use. [Agent guide](AGENT_GUIDE.md)

[Project site](https://maciejpvp.github.io/Laytrace/) · [MIT License](LICENSE)
