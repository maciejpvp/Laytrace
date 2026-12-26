# Visualize a Terraform plan before applying it

Laytrace turns a Terraform plan into an interactive AWS architecture diagram and a resource change list. Review creates, updates, deletes, and replacements alongside their infrastructure dependencies before running `terraform apply`.

## Review a sample plan offline

[Open the interactive Terraform review demo](https://maciejpvp.github.io/Laytrace/terraform-review.html). It is generated from the same synthetic shop plan and DOT files used below.

From a checkout of the [Laytrace repository](https://github.com/maciejpvp/Laytrace), run these commands with the [Laytrace CLI installed](https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md#standalone-cli). The sample needs neither Terraform nor cloud credentials. Use fresh output filenames.

```sh
laytrace render --offline --provider=terraform \
  --input testdata/terraform/shop.plan.json \
  --input testdata/terraform/shop.plan.dot \
  --output shop-review.html --graph-output shop-review.json
laytrace query --input shop-review.json --summary
```

The report contains **2 creates, 1 update, 1 delete, 2 replacements, and 3 unchanged resources**. Open `shop-review.html` in a browser to work through the change:

1. In **Resource changes**, find the new API Gateway REST API `shop`, updated Lambda `run`, and deleted S3 bucket `legacy`.
2. Inspect the SQS queues. `incoming` is deleted before it is recreated, which can interrupt service. `jobs["slow"]` is created before the old queue is deleted. Its inspector lists the triggering paths recorded in the sample.
3. Use **Infrastructure** and switch between **Before** and **After**. The Lambda `run` depends on the legacy S3 bucket before the change. The after view shows its new queue dependencies and the new API's dependency on the Lambda. Open the Lambda inspector and select **Show dependents** to trace which resources rely on it in the chosen view.

## Inspect a specific attribute change

Use a change rule when the approval depends on a particular scalar field. This sample flags an S3 bucket whose effective `Backup` tag changes to `full`.

```sh
laytrace render --provider=terraform \
  --input testdata/terraform/change-rules.plan.json \
  --change-rules testdata/terraform/change-rules.json \
  --output tag-review.html --graph-output tag-review.json
laytrace query --input tag-review.json --name first
```

Open the S3 bucket `first` in the inspector. The rule shows `tags_all.Backup` changing from `daily` to `full` because it opts into `showValues`. Unknown and sensitive values are unavailable. For selected AWS networking fields, use the exact Terraform resource type and object path from your plan. Use the original plan for a full attribute diff, including collections such as security group ingress rules.

## Review your own Terraform plan

```sh
laytrace preview --provider=terraform --no-open \
  --output review.html --graph-output review.json
```

Run from an initialized Terraform project with its intended workspace, variables, backend, and credentials. Laytrace runs `terraform plan` and reads the saved plan using `terraform show -json` and the detailed `terraform graph -type=plan`. For an existing plan, pass the JSON to `render` and optionally add DOT generated from that same plan. See the [saved input commands](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#render-saved-infrastructure-data).

Before links use recorded state dependencies. After links use configuration references, with DOT supplying dependencies through local values where available. To review a VPC or subnet change, search for the resource in Infrastructure and compare the links in each view. Inspect a connected security group or IAM resource through the graph when the input contains that relationship. The links describe recorded configuration and dependencies. For reachability, policy evaluation, and downtime, use the checks appropriate to your deployment.

Replacement order comes from Terraform's action sequence. The inspector can show replacement reasons and trigger paths when the plan supplies them. A resource removed from Terraform management but kept by the provider appears as **Retain**. Review the report before sharing it and keep raw Terraform plans private.
