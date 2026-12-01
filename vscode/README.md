# Laytrace — Infrastructure Diagrams

Generate an interactive infrastructure diagram from a Pulumi preview, AWS CDK diff, or Terraform plan in VS Code. Explore dependencies and review planned changes before you deploy. Pulumi and AWS CDK projects can also show estimated AWS costs.

![AWS architecture diagram showing planned changes and dependencies for a Lambda function](https://raw.githubusercontent.com/maciejpvp/Laytrace/main/docs/images/demo-flow.png)

## Open your first report

1. Install **Laytrace — Infrastructure Diagrams** in desktop VS Code. For a manual install, download the universal `.vsix` from [Laytrace releases](https://github.com/maciejpvp/Laytrace/releases) and choose **Install from VSIX…** in the Extensions menu.
2. Select **Getting Started** in the first-run notification to open the Laytrace wizard. It shows where to find Laytrace and how to open the sample report offline without a project, AWS account, or provider tools. To go straight to report setup, click **Laytrace** on the right side of the status bar or run **Laytrace: Open** from the Command Palette (`F1`).
3. For your own report, open a trusted local workspace, choose the project folder in Laytrace, and select **Generate report**. Laytrace runs the preview without deploying resources, saves `laytrace.html` in the project folder, and opens it in a **Laytrace Report** editor tab.

## Project requirements

| Tool | Project folder | What to set up |
| --- | --- | --- |
| Pulumi | Contains `Pulumi.yaml` or `Pulumi.yml` | Install the Pulumi CLI and project dependencies. Log in to the backend, select a stack, and configure its provider credentials. |
| AWS CDK | Contains `cdk.json` | Install the project dependencies and make the CDK CLI available locally or on `PATH`. Configure AWS credentials with read access to CloudFormation in the target account and region. |
| Terraform | Contains `.tf` or `.tf.json` configuration | Install Terraform on `PATH`, run `terraform init` in the project folder, and configure the workspace, variables, and credentials required by the project. |

The extension bundles Laytrace for macOS, Windows, and Linux on x64 and ARM64. Generating a report runs your IaC project code and requires a trusted local workspace. [Provider requirements and preview behavior](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#preview-planned-changes)

## Estimate AWS costs

Select **Include AWS cost estimates** to fetch prices for supported resources. Workflow estimates depend on usage, such as run frequency and data volume. Laytrace uses `cost-assumptions.json` when it exists in the project folder. Use **Copy cost-estimate prompt for AI** if you want your coding assistant to help prepare that file, then generate the report again.

## Troubleshooting

- **Can't find Laytrace?** Run **Laytrace: Getting Started** or **Laytrace: Open** from the Command Palette (`F1`).
- **Generate report is disabled?** Read the reason next to the button. Open a local folder, manage Workspace Trust, or choose the folder containing your IaC project configuration.
- **Preview failed?** Follow the error shown in the panel. **Show output** opens the Laytrace log. Provider tools may need working credentials, project dependencies, or an active Pulumi stack.
