# Laytrace — Visual infrastructure change review for Terraform, Pulumi, and AWS CDK

**README** · [INSTALL](docs/INSTALL.md) · [USAGE](docs/USAGE.md) · [AGENT_GUIDE](AGENT_GUIDE.md)

See what an AWS deployment will change before you approve it. Laytrace is an open-source, [MIT-licensed](LICENSE) tool that turns Terraform plans, Pulumi previews, and AWS CDK diffs into interactive architecture diagrams and resource change reports. See what will be created, updated, deleted, or replaced, then inspect the dependencies around each change.

[Open the Terraform review demo](https://maciejpvp.github.io/Laytrace/terraform-review.html) · [Reproduce the example](docs/guides/terraform.md#review-a-sample-plan-offline) · [Install in VS Code](docs/INSTALL.md#vs-code) · [Install the CLI](docs/INSTALL.md#standalone-cli)

## Ask your AI agent to diagram a codebase

Use the **laytrace-diagram** skill in Codex or Claude Code to understand an unfamiliar repository, trace a request, or review a change. Your agent reads the code and tests, builds the diagram, and links an interactive HTML file that works offline. No infrastructure project or cloud account is required.

[Ask your agent to set up the skill](docs/guides/diagrams.md#ask-your-agent-to-set-up-laytrace-once) · [Explore a checkout workflow](https://maciejpvp.github.io/Laytrace/payment-api.html#workflow=checkout) · [See a migration review](https://maciejpvp.github.io/Laytrace/changes.html)

Try the [checkout catalog](docs/examples/architecture-v2.json) to explore application traffic, separate Kubernetes and Compose environments, and workflows as graphs. The skill asks before saving reusable project knowledge. [Export a view or group](docs/USAGE.md#diagram-document-v2) as a standalone PNG.

After setup, start a new session in your project and paste a prompt.

**Codex** · Understand a repo

```text
$laytrace-diagram Show me how this app works. Trace one common user action
from start to finish. Include source locations and link the offline HTML.
```

**Claude Code** · Review a branch

```text
/laytrace-diagram Compare this branch with main. Show which components
and calls changed or disappeared. Give me the HTML and a PNG for the PR.
```

Open the HTML and choose **Workflows** to follow a request. Select a component to inspect its functions or **Explore inside** for a closer look. To refine the report, ask the same agent to “show the failure path, verify it against the tests, and update the diagram.”

[More prompts and a guided walkthrough](docs/guides/diagrams.md) · [PNG export requirements](docs/INSTALL.md#browser-for-png-export)

### How Laytrace works

![Laytrace CLI routes infrastructure inputs and diagram JSON through a shared graph to an HTML report. The PNG exporter uses headless Chromium to capture a selected view.](docs/examples/laytrace/overview.png)

[Interactive HTML report](docs/examples/laytrace/laytrace.html) · [Report generation PNG](docs/examples/laytrace/report-generation.png) · [PNG export workflow](docs/examples/laytrace/png-export.png) · [Editable JSON](docs/examples/laytrace/laytrace.json)

Download the HTML and open it locally to switch views and inspect component details offline.

## What you can review by provider

| Capability | [Terraform](docs/guides/terraform.md) | [Pulumi](docs/guides/pulumi.md) | [AWS CDK](docs/guides/aws-cdk.md) |
| --- | --- | --- | --- |
| Live preview | Terraform plan for the selected workspace | Pulumi preview for the selected stacks | CDK diff against deployed CloudFormation |
| Saved inputs | Plan JSON and optional DOT from the same plan | JSON preview or v3 stack export. The export is a snapshot. | Synthesized CloudFormation JSON template as a snapshot |
| Resource changes | Create, update, delete, replace, and retain where reported | Create, update, delete, replace, and retain where reported | Create, update, delete, replace, or **May replace**, depending on the diff |
| Dependency comparison | Before links from state and after links from configuration and optional DOT | Before and after links for resources in the preview. Stack references resolve within the selection. | Proposed template links. Deleted resources appear without their former links. |
| Replacement evidence | Order, reason, and trigger paths when present in the plan | Order and trigger paths when present in the preview | Template-based **May replace** or CloudFormation change-set classification for eligible stacks |
| Selected field comparisons | Opt-in rules in live previews and saved plans | Opt-in rules in live previews | Opt-in rules in live previews. Displayed values are limited to literal tags. |

Use the visual infrastructure diff to trace direct and indirect dependents, check what a delete or replacement could affect, and inspect evidence for detected links. The report can show VPCs, subnets, security groups, and IAM resources present in its inputs. Relationships depend on what the provider records and what Laytrace recognizes. The inspector shows resource identity, detected relationships, and opt-in field values where supported. Full property diffs, source-code navigation, effective IAM permissions, and network reachability are outside its scope.

Run Laytrace as a local CLI or in desktop VS Code. Rendering saved inputs works locally. Released builds load the infrastructure viewer from a version-pinned CDN by default. Use `--offline` to embed the viewer and open the report without internet access. Share the file directly or host it on your own static server. Live previews use your configured IaC tools and may require backend or cloud access.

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

![Laytrace in VS Code opens a Terraform report, expands the resource change list, and inspects an EventBridge connection in the interactive diagram](docs/images/vscode-demo.gif)

## What you can do with a report

- **Review a deployment plan.** Scan planned changes and open individual resources to inspect what changes and which connections Laytrace found.
- **Explore the architecture.** Use **Flow** to follow events and invocations, and **Infrastructure** to browse resources and deployment dependencies. Use `--offline` to share a report with anyone who needs to review it without internet access.
- **Estimate AWS costs.** Compare available before-and-after estimates using your expected traffic. [AWS cost guide](docs/USAGE.md#estimate-aws-costs)
- **Give a coding agent structured results.** Generate HTML and graph JSON in one run so the agent can query changes and link you to the report. Copy the guide into your repo's `AGENTS.md` for repeat use. [Agent guide](AGENT_GUIDE.md) · [Agent installation](docs/INSTALL.md#let-your-agent-install-it)

[Project site](https://maciejpvp.github.io/Laytrace/) · [MIT License](LICENSE)
