# Laytrace for VS Code

Open Laytrace from the right side of the status bar or run **Laytrace: Open** from the Command Palette. Choose the IaC project folder and provider, then select **Generate**. The report is saved as `laytrace.html` in the project folder and opens in a **Laytrace Report** editor tab.

## Install

Download the universal VSIX from [Laytrace releases](https://github.com/maciejpvp/Laytrace/releases). In desktop VS Code, open Extensions and select **Install from VSIX…** from the `…` menu. The extension includes Laytrace for macOS, Windows, and Linux on x64 and ARM64. Use a trusted local workspace and install the [provider tools and project dependencies](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#preview-planned-changes) for Pulumi or AWS CDK before generating a report.

## Estimate costs

Turn on **Enable cost estimate** to include AWS prices and estimates for supported resources. Workflow totals depend on usage, such as how often a workflow runs and how much data it processes. Laytrace automatically uses `cost-assumptions.json` if it exists in the selected project folder. To prepare this optional file, select **Copy cost-estimate prompt for AI**, paste it into your coding assistant, then generate the report.
