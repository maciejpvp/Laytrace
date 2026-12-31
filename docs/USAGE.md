# Use Laytrace in your project

[README](../README.md) · [INSTALL](INSTALL.md) · **USAGE** · [AGENT_GUIDE](../AGENT_GUIDE.md)

For deployment plan visualization examples and provider-specific coverage, see the [Terraform plan guide](guides/terraform.md), [Pulumi preview guide](guides/pulumi.md), or [AWS CDK diff guide](guides/aws-cdk.md).

## Application diagrams

[Set up the diagram skill](guides/diagrams.md#ask-your-agent-to-set-up-laytrace-once), start a new session in your project, and ask your agent to trace a feature. Use `$laytrace-diagram` in Codex or `/laytrace-diagram` in Claude Code.

```text
$laytrace-diagram Trace how this app saves a record. Include validation,
storage and failure paths. Link the offline HTML and a workflow PNG.
```

[Walk through the result](guides/diagrams.md#check-the-result-and-ask-follow-up-questions) · [Try the Payment API demo](https://maciejpvp.github.io/Laytrace/payment-api.html) · [More prompts](../skills/laytrace-diagram/example-prompt.md)

### CLI reference for agents and troubleshooting

The skill handles authoring and rendering. To reproduce a run from a Laytrace checkout, use the bundled examples below.

```sh
laytrace diagram --list-icons
laytrace diagram docs/examples/desktop.json -o desktop.html
laytrace snapshot desktop.html --workflow save -o save.png
laytrace diagram docs/examples/architecture.example.json -o architecture.html
laytrace snapshot architecture.html -o overview.png
laytrace snapshot architecture.html --workflow image-processing -o processing.png
laytrace snapshot architecture.html --workflow search --size 1920x1080 --theme light -o search.png
laytrace diagram docs/examples/payment-api.json -o payment.html
laytrace snapshot payment.html --workflow checkout -o checkout.png
```

`diagram` embeds all assets and leaves opening the file to you. Its JSON result contains `output` and `workflows` (an array of ID and name pairs). Choose a workflow graph from **Workflows** or append `#workflow=image-processing` to the HTML URL. Tab to a component, connection label or message and press Enter to open the inspector. Use Tab and Enter to follow links and expand sections. Escape closes the panel. Press `/` to search for components, functions, endpoints or message labels across views, then Enter for the first match. Use the zoom controls and scroll to inspect large views. On small screens the diagram opens zoomed in for readability. **Fit** shows the entire diagram.

In the [proposed Payment API](examples/payment-api.json), select **2 operations** to inspect both requests on one arrow. Follow **Handler** to the function, or select **Payment Service → Explore inside** for its implementation diagram. The **+** button on a card opens the same diagram directly. The left arrow returns to the parent. Browser history and URLs such as `#component=payment` also work. Choose **Authorize a payment** and inspect Create payment and the second Authorize charge for the inherited contract and retry condition. Details stay in the offline HTML. PNGs show the overview or chosen workflow without the inspector or controls.

`snapshot` accepts HTML from `diagram`. It reads only the document, validates it and renders a new page with the bundled viewer in [local headless Chromium](INSTALL.md#browser-for-png-export). It ignores scripts and graph data from the input page. The default is the dark authored view (overview for v1) with automatic padded bounds up to 4096 pixels per side. Choose `--theme light` or `--theme dark`. Explicit dimensions range from 240 to 4096 pixels per side. The image is centered and scaled uniformly. If labels become small, choose a larger size or focus the document on fewer participants. Browser capture times out after 30 seconds.

Snapshot JSON contains `output` and `view` (a typed selector for v2 or --view, the workflow ID for --workflow, or `overview` for bare v1). Both commands accept `-o` or `--output`. Use a separate destination for each file. A successful write replaces an existing destination. Errors go to stderr with nonzero exit status and leave earlier files intact.

### Show implementation changes

Ask the agent to “implement X, then show the changes in Laytrace”. The agent compares the relevant code before and after the task, identifies the baseline in `source` and writes the statuses into JSON. Laytrace renders that comparison offline.

Try [the payment migration](examples/changes.json) with `laytrace diagram docs/examples/changes.json -o changes.html`. Open **Component changes** to jump to a changed component in the current overview. Select the labeled arrows to inspect current and historical operations separately. Deleted components stay visible and deleted calls use dashed lines.

Use optional `change` on nodes, functions, standalone endpoints, connections, workflows and inline messages. Values are `created` (+), `modified` (~), `deleted` (−) and `unchanged` (=, also accepted as `not-modified`). Omit the field when the status is unknown or irrelevant. Mark parent components explicitly. An operation reference inherits the connection's status. Keep referenced IDs present even when showing deleted elements.

### Diagram document v2

The [checkout catalog](examples/architecture-v2.json) follows the [v2 schema](../skills/laytrace-diagram/references/schema-v2.json). It uses the same 1 MiB and 32-level JSON limits as v1. The CLI checks references, group parents, workflow reachability and control degrees. Each view lists its nodes and connections explicitly. The defaultView selects a named view or workflow. Use one infrastructure view per environment. Use groups for collapsible physical or logical boundaries, and a module or domain view for a focused explanation.

```sh
laytrace diagram docs/examples/architecture-v2.json -o checkout.html
laytrace snapshot checkout.html --view view:app -o app.png
laytrace snapshot checkout.html --view view:entry --size 800x450 --theme light -o entry.png
laytrace snapshot checkout.html --view view:compose -o compose.png
laytrace snapshot checkout.html --view group:app/billing -o billing.png
laytrace snapshot checkout.html --view view:payments -o payments.png
laytrace snapshot checkout.html --view workflow:auth --size 1920x1080 -o auth.png
laytrace snapshot payment.html --view component:payment -o internals.png
```

Choose one returned `selectors` entry with `--view` or use `--workflow ID`. An explicitly selected deleted workflow is labeled as historical. V1 also accepts `view:overview`. Browser links include `#view=group%3Aapp%2Fbilling`. Group exports include external endpoints. Use **Views → Expand all** to reveal members. Prefer focused views at narrow embedding widths.

Give each interaction one operation ID or inline message. Use separate directed replies. Control transitions express execution order only. Give decisions distinct outcomes, loops a labeled retry, concurrent branches a fork and matching join with sync all or any, and independent endings a fork with sync independent. Document ongoing waits. Keep deleted operations in review and provide a comparison base, target and attribution scope for statuses. Without a reliable baseline use comparison.limitation and omit statuses. Record inferred evidence with a relative file and reason. Check all text manually for sensitive material before writing anything.

For optional persistence see the [knowledge command guide](../skills/laytrace-diagram/references/knowledge.md). Direct diagram and snapshot commands work without a project or saved preference.

### Diagram document v1

Use the [JSON Schema](../skills/laytrace-diagram/references/schema.json) and check the result with `laytrace diagram`, which also enforces ID uniqueness and reference integrity. Supply one UTF-8 JSON object up to 1 MiB. Names are case-sensitive. Unknown fields, duplicate object keys and nulls are rejected. All display text is plain text.

| Field | Contract |
| --- | --- |
| `schemaVersion`, `title`, `source` | Version 1, nonblank title up to 100 characters and optional evidence or proposal text up to 500 characters |
| `nodes` | 1–32 objects with unique `id`, display `name`, optional `description` and optional `icon`. Use the JSON array from `--list-icons`, e.g. `lucide:monitor` or `aws:s3`. |
| `connections` | Required array of 0–64 directed messages. Isolated nodes are allowed. Compatible repeated pairs share one overview edge with distinct interactions in its details. |
| `workflows` | Optional array of up to 12 objects with unique `id`, `name` and 1–24 ordered `steps`. Repeated appearances link to the same component. |
| Message | Existing node IDs in `from` and `to`, a nonblank `label` and optional `description`. Workflow calls, repeats and replies need no matching overview edge. |
| Decision | A step with a nonblank question in `decision` and `yes` and `no` arrays of 1–8 messages each. Branches cannot nest. Later steps are common to both outcomes. |

IDs use 1–64 ASCII letters, digits, underscores or hyphens and start with a letter or digit. Node and workflow IDs have separate namespaces. Names are nonblank and up to 48 characters, labels and questions up to 96, descriptions up to 1000.

The image example follows upload through moderation, then either deletes the rejected image or labels, embeds and indexes the accepted image. The decision is the last top-level step so deletion ends that path. The search workflow follows the request from browser to API and search function, embeds the query, looks up matches and returns results to the browser.

### Optional technical details

Start with components and connections. Add only facts relevant to the question. Laytrace derives dependencies, incoming endpoints and workflow links from the document. It never queries a model, reads source files or executes supplied code. Anyone with the HTML can read the entire document, including collapsed sections. Remove secrets and private payloads before sharing.

| Where | Optional fields |
| --- | --- |
| Node | `responsibilities` (up to 32 strings), `configuration` (field map), `functions` (up to 64 objects with local `id` and `name`), `endpoints` (up to 64 details objects with required `endpoint` for routes without a drawn caller) |
| Node or function | `input` and `output`, each a type name or a nonempty field map |
| Node's `internals` | Another `{ "nodes": [...], "connections": [...] }` with the same per-view limits. IDs and links are local. Up to four levels below the overview. Workflows live at the root. |
| Connection | Optional `id` unique among connections in this view. The viewer groups operations by ordered pair, preserving author order even for identical labels. |
| Message `details` or standalone endpoint | `protocol`, `method`, `endpoint`, `authentication`, `mode` (`sync` or `async`), `targetFunction`, `request` and `response`. The latter two accept the same shapes as inputs and outputs. |
| Node, function or details | `description`, `errors` (field map), `source` (file, symbol and line as text), `code` (up to 4000 characters), `sections` (up to 16 objects with nonblank `title` up to 96 and `text` up to 2000 characters) |
| Workflow call or branch message | Use an inline message or `{"operation":"create"}` to reuse a root connection. Both accept optional `condition`. Use a separate inline message for a reply. |

`targetFunction` resolves on the destination node, or the owner of a standalone endpoint. Missing request, response, errors and source inherit the function's input, output, errors and source respectively. Explicit values replace each field independently. Use `"errors": {}` or `"source": ""` to clear an inherited value. Field maps contain up to 64 nonblank key/value pairs, with keys up to 96 characters. Technical strings and field values default to a 500-character limit. Use names for nested types and generic sections for domain-specific notes.

## Generate a report

1. Check that `laytrace --version` works. Use `Laytrace --version` for a source install. [Installation options](INSTALL.md)
2. Identify the IaC project directory and the intended stack, account and region, or workspace. With several candidates, use the target named by the user or ask which one to review.
3. Use [`preview`](#preview-planned-changes) for a configured project you can run. Use [`render`](#render-saved-infrastructure-data) when you already have current saved inputs. Use fresh output filenames or an existing, dedicated output directory so each report belongs to the current run.
4. Save HTML for the user and graph JSON for [`query --summary`](#use-laytrace-with-a-coding-agent). Open the HTML in a browser or return its absolute path. State which project and baseline you reviewed.

| Task | Command | Result |
| --- | --- | --- |
| Review planned changes from a configured project | `laytrace preview --provider NAME --no-open --output review.html --graph-output review.json` | HTML and normalized graph JSON |
| Generate a report from a saved plan, preview, export, or template | `laytrace render --provider NAME --input FILE --output review.html --graph-output review.json` | HTML and normalized graph JSON |
| Export only the graph from saved provider data | `laytrace graph --provider NAME --input FILE --output review.json` | Normalized graph JSON |
| Inspect a generated graph | `laytrace query --input review.json --summary` | JSON on standard output |

HTML reports use a version-pinned jsDelivr CDN by default. Report generation works locally, and opening the HTML downloads the viewer's JavaScript and CSS. The graph and cost data remain embedded locally. Use `--offline` with `preview`, `render`, or `mock-topology` to embed all viewer assets and open the HTML without internet access. VS Code uses its packaged viewer. Source builds use a pinned, published viewer when the bundled assets match it. Otherwise they embed the local viewer automatically.

Replace `NAME` with a provider from the table and `FILE` with the path to the saved input. Use a saved plan or preview to review planned changes. A stack export or synthesized template describes a snapshot.

| Provider | Project directory for `preview` | File inputs for `render` and `graph` |
| --- | --- | --- |
| `pulumi` | Contains `Pulumi.yaml` or `Pulumi.yml` | Pulumi v3 stack exports or a single JSON preview document with `steps` |
| `aws-cdk` | Contains `cdk.json` | Synthesized CloudFormation templates in JSON format |
| `terraform` | Contains `.tf` or `.tf.json` configuration | Terraform plan JSON and an optional Terraform plan graph in DOT format |

### Try the CLI with sample data

Run these commands in an empty folder. The sample uses a saved Pulumi preview and works without an IaC CLI, cloud credentials, or an account. Only the download requires internet access. In Windows PowerShell, use `curl.exe` for the download.

```bash
curl -fsSLo preview.json https://raw.githubusercontent.com/maciejpvp/Laytrace/main/docs/examples/image-pipeline.preview.json
laytrace render --offline --provider=pulumi --input preview.json --output review.html --graph-output review.json
laytrace query --input review.json --summary
```

Open `review.html` in a browser for the diagram. The last command summarizes resource and planned-change counts, along with coverage notes from `review.json`.

## Preview planned changes

Run one command from the project directory, after meeting the requirements below. Each example writes `review.html` and `review.json` there. Pick unused paths if those filenames already exist.

| Project | Command |
| --- | --- |
| Pulumi | `laytrace preview --provider=pulumi --no-open --output review.html --graph-output review.json` |
| AWS CDK | `laytrace preview --provider=aws-cdk --no-open --output review.html --graph-output review.json` |
| Terraform | `laytrace preview --provider=terraform --no-open --output review.html --graph-output review.json` |

Without output flags, `preview` writes `laytrace.html` and opens it in your browser. `--no-open` is useful for agents and CI. Each requested output is replaced only after its write succeeds. If JSON fails after HTML was saved, the command returns an error and prints the paths it saved.

- **Pulumi** uses the active stack and runs `pulumi preview --json --show-sames --non-interactive --refresh=true --show-replacement-steps`. Install the Pulumi CLI, select a stack with `pulumi stack select`, and configure the backend access, dependencies, and provider credentials your project needs. The preview reads the live state of managed resources so the plan can account for drift.
- **AWS CDK** uses the project-local CDK CLI when available and otherwise looks for `cdk` on your `PATH`. It synthesizes and compares templates with context lookups disabled. The default `--cdk-diff-method=template` requires CloudFormation read access in the target account and region. To use CloudFormation's replacement classification, run `laytrace preview --provider=aws-cdk --cdk-diff-method=change-set`. This mode requires a CDK CLI that supports named diff change sets and the AWS CLI with `cloudformation:DescribeStacks` access to each stack account. Each stack needs a concrete account and region and must already be deployed in a stable state. Use template diff for a new stack or during deployment. The CDK deploy role needs permission to create and remove temporary CloudFormation change sets. Use a role without `cloudformation:DeleteStack` to protect against a concurrent stack deletion or recreation after the preflight check. CDK may publish assets. On cancellation or timeout, Laytrace gives CDK up to two minutes to finish and clean up, then identifies the change set if cleanup could not be confirmed. In a mixed report, the flag applies to all CDK targets.
- **Terraform** uses the `terraform` binary on your `PATH` and plans against the selected Terraform workspace. Run `terraform init` in the project folder first and provide the input variables, backend access, and credentials the project requires. Laytrace runs `terraform plan` non-interactively and reads the same saved plan with `terraform show -json` and `terraform graph -type=plan`. It removes the temporary plan and JSON after preview.

Preview workflows can execute IaC project code, including Terraform external data sources, without deploying resources. Run a preview in a trusted project. If the required tool, credentials, or project configuration is missing, use a current saved artifact when available. Saved-file workflows read the input locally without invoking provider tools. In VS Code, choose **Laytrace** in the status bar, select the project folder, and click **Generate report**.

### Preview several Pulumi stacks together

From your repository root, repeat `--project` with each fully qualified stack name and its Pulumi project directory. The report groups resources by stack and links each `StackReference` to its target when that stack is included.

```bash
laytrace preview --provider=pulumi \
  --project example/base/dev=infra/base \
  --project example/separation/dev=infra/separation \
  --project example/transcription/dev=infra/transcription
```

In VS Code, choose the repository root as the project folder and click **Scan** to discover infrastructure in subfolders. Check the Pulumi stacks, AWS CDK projects, and Terraform root projects to include, then click **Generate report**. A CDK selection previews all stacks in that CDK app. A Terraform selection uses the project's active workspace and includes its child modules automatically. From a Pulumi project folder, use **Add Pulumi stacks…** to select stacks in that project. Open the **Infrastructure** view to see stack groups and their dependencies.

Each preview reads referenced outputs from the last successful update of the target stack. A new output proposed by one preview becomes available to dependent stacks after it is deployed.

Use `--target aws-cdk=DIRECTORY` or `--target terraform=DIRECTORY` to include additional projects in the same report. Repeat `--target` as needed, and omit `--provider` when using it. Pulumi stack references are resolved among selected Pulumi stacks. CDK and Terraform relationships come from each project's preview.

## Use Laytrace with a coding agent

For a one-off review, give your agent this usage guide and tell it which project or stack to review. For repeat use, copy the [AGENT_GUIDE Markdown](https://raw.githubusercontent.com/maciejpvp/Laytrace/main/AGENT_GUIDE.md) into the `AGENTS.md` at your repository root, preserving any existing instructions. If your agent needs the CLI, start with the [installation prompt](INSTALL.md#let-your-agent-install-it).

Try “Add a dead-letter queue to UploadsQueue and show me the Laytrace report.” The `infra-report` skill generates a local HTML report after the edit, then links it and summarizes the plan.

Generate a report with `--graph-output review.json` as shown above. Once that run has saved the graph, query it for totals, changes, or a specific resource. Replace `UploadsQueue` with the exact resource name you want to inspect.

```bash
laytrace query --input review.json --summary
laytrace query --input review.json --changed
laytrace query --input review.json --name UploadsQueue
```

Use a new file or a previous Laytrace report of the matching type for each JSON output. `query` prints JSON and exits. A single match includes direct relationships and evidence. CDK preview relationships describe the target template, and results identify graph coverage and omitted references. [Query options](../AGENT_GUIDE.md#query-a-graph)

If the run saved only HTML, link to that report and tell the user which JSON output failed. If preview is blocked and there is no current saved input, report the missing tool, target, or access. Query files produced by the current run when describing current changes. Keep raw provider artifacts private and generated reports out of commits unless requested.

`query --change replace` includes possible CDK replacements. A possible replacement has `change: "update"` and `mayReplace: true`. Terraform and Pulumi reports show the planned replacement order and trigger attributes when the input includes them. Deleting first can interrupt availability. Pulumi reports a deletion pending from an earlier replacement as a previous instance.

Resources removed from management but kept by the provider appear as
**Retain** in the HTML report. In graph JSON, these removals have
`change: "delete"` and `retained: true`. Query summaries count them in
`retainedRemovals` as well as in the `delete` total. A Terraform replacement
that keeps the previous resource shows **Retain → Create** or **Create → Retain**.

Report generation, queries, and rendering use no LLM calls inside Laytrace.

## Highlight changes to resource fields

Change rules are available starting in Laytrace 0.2.5. Run `laytrace preview --help` to check for `--change-rules` in your installed build.

Pass `--change-rules rules.json` to `preview` for Terraform, Pulumi, or AWS CDK.
For a saved Terraform plan, pass the same flag to `render`. In VS Code, select the JSON file under **Report options → Change rules file** before generating the report.
For an agent workflow covering exact types, paths, and verification, see
[Write change rules for the user](../AGENT_GUIDE.md#write-change-rules-for-the-user).

```json
[
  {
    "id": "full-backup",
    "message": "Full backup enabled",
    "resourceType": "aws_s3_bucket",
    "path": ["tags_all", "Backup"],
    "becomes": "full",
    "color": "#F59E0B",
    "showValues": true
  },
  {
    "id": "log-retention",
    "message": "Log retention changed",
    "resourceType": "aws_cloudwatch_log_group",
    "path": ["retention_in_days"],
    "changed": true
  }
]
```

```sh
laytrace preview --provider terraform --change-rules rules.json
laytrace render --provider terraform --input plan.json --change-rules rules.json \
  --output report.html --graph-output graph.json
```

For Terraform AWS resources such as S3 buckets, `tags_all` contains the effective
tags, including tags inherited from the provider's `default_tags`. Use `tags`
when the rule should check only tags set directly on the resource.

Give each rule a unique ID, an exact resource type, and an array of
object keys. `changed: true` covers adding, removing, or changing the field.
`becomes` matches a transition to a string, number, boolean, or explicit
`null`. A missing field and a field set to `null` are distinct. Rules apply
to managed resources, including planned creates and deletes. Removing a
resource from management while retaining it does not trigger field rules.

For Pulumi and AWS CDK, the following rules flag a transition to `full` for
the `Backup` tag. Use the exact type in your preview. For example, an older
Pulumi bucket can have type `aws:s3/bucket:Bucket`.

```json
[
  {
    "id": "pulumi-full-backup",
    "message": "Full backup enabled",
    "resourceType": "aws:s3/bucketV2:BucketV2",
    "path": ["tags", "Backup"],
    "becomes": "full",
    "showValues": true
  },
  {
    "id": "cdk-full-backup",
    "message": "Full backup enabled",
    "resourceType": "AWS::S3::Bucket",
    "path": ["Tags", "Backup"],
    "becomes": "full",
    "showValues": true
  }
]
```

Pulumi compares resource inputs and the effective AWS tag map from the two
preview states. AWS CDK compares
synthesized CloudFormation properties with the deployed template. The CDK
comparison uses the AWS CLI and `cloudformation:GetTemplate` access in the stack's
account and region. With rules enabled, the CDK diff also uses the original
deployed template and ignores `CDK_TEMPLATE` and `CDK_PROCESSED`. CDK rules
address tags by key, independent of tag order.
Use AWS CLI credentials for the account resolved by the CDK diff. Laytrace
honors `CDK_PROFILE` when reading the deployed template and skips rule
evaluation if it cannot verify the stack's account and region.
CloudFormation references and values resolved at deployment are unavailable to rules.
For bulk tagging in CDK, apply a tag aspect such as `Tags.of(scope).add("Backup", "full")`
and verify that it appears under the bucket's `Properties.Tags` in the synthesized
template. Tags supplied only as stack tags through `StackProps.tags` are outside
the resource comparison. Pulumi's `tags` path checks resource inputs, including
a shared tag map passed to each bucket. To check effective tags including
provider `defaultTags`, use `["tagsAll", "Backup"]`. This path reads the
effective AWS tag map from each side of the preview and reports unavailable
results if a required output is missing, unknown, or masked. Laytrace reads the
Pulumi event log for rules targeting `tagsAll` so it can check proposed values
the summary can omit. To catch a change to the provider default itself, use
`"resourceType": "pulumi:providers:aws"` with
`"path": ["defaultTags", "tags", "Backup"]`. That rule flags the provider
configuration change alongside any verified bucket matches.
Changes made directly in AWS are visible to a rule only when the preview exposes
the change as a before-and-after field transition.
If the deployed template is unreadable, the preview still reports the stack and
marks applicable rules as unavailable.

Open **Resource changes** to see counts and filter by rule. The resource
inspector shows each matched rule and the path it checked. Use `color` with
`#RGB` or `#RRGGBB` to override the resource card border for creates and
ordinary updates. When several matching rules specify a color, the first one
in the file wins. Planned deletions and replacements use red and retain
distinct status labels. AWS CDK template diffs also show **May replace** in
red when replacement is possible. These statuses take precedence over rule
colors.

Set `showValues: true` to include before and after scalar values for the
matched field in the inspector and graph JSON. Graph JSON stores the values as
JSON literals inside strings and omits the corresponding key for a missing
field. Values are omitted by default. For AWS CDK, only literal tag values can
appear in the report. Unknown fields and fields marked secret or sensitive
count as cases that could not be evaluated. The panel lists evaluated and
skipped projects or stacks.

## Estimate AWS costs

Add `--costs` to `preview` or `render` to fetch regional AWS on-demand prices. In VS Code, select **Include AWS cost estimates**. For machine-readable cost data, add `--cost-output costs.json` to the CLI run. Open **Costs** in the HTML to see estimates by service and modeled workflow.

| View | What you can inspect |
| --- | --- |
| **Services** | Fixed charges, usage charges, and an estimated monthly total per AWS service with [workload assumptions](#import-workload-assumptions). |
| **Workflows** | Cost per run, per million runs, or per month at your expected traffic. Open a modeled workflow to see its resource steps, billable operations, and pricing assumptions. |
| **Compare** | Before and After estimates for previews with both states. Use the same rates and traffic to see how a change affects costs. |
| **AWS catalog rates** | Published unit prices for detected services, including prices for charges whose usage is unknown. |

```bash
laytrace preview --provider=aws-cdk --costs
laytrace render --provider=pulumi --input stack.json --output report.html --costs --cost-region eu-west-1
```

In the resource cost view, **Monthly** shows provisioned charges
for a 730-hour month. **Per 1M** shows additional usage charges for one million
incoming requests. Adjust operations per request and Lambda duration under
**Usage assumptions**. **Compare** uses the same workload and prices for both
states. Partial totals include the charges Laytrace could estimate. Open the
info icon in a cell to see what is missing.

`--costs` discovers service offers in the AWS Price List index. Unknown usage
quantities appear as unavailable estimates and are excluded from the partial
total. The saved report and workload controls work offline when generated with `--offline`. The fallback region is
`--cost-region`, then `AWS_REGION` or `AWS_DEFAULT_REGION`, then `us-east-1`.
For CDK comparisons, install AWS CLI and configure access to read the deployed
CloudFormation template in the stack's account and region. Pulumi comparisons
use the old and new resource state in the preview. A stack export or synthesized
template on its own shows a single estimate.

Automatic estimates cover common Lambda, API Gateway, AppSync, DynamoDB, S3,
SQS, SNS and EventBridge charges, plus basic EC2, EBS, RDS, NAT Gateway and load
balancer capacity. S3 starts with Standard read requests. Estimates are in USD
and exclude account discounts, taxes, and free tier. Workflow assumptions
can add usage such as S3 internet egress. The actual bill also depends on
resource configuration and usage that IaC may not describe.

### Import workload assumptions

Use the portable [cost-estimate skill](../skills/cost-estimate/SKILL.md) to analyze a repository
and generate `cost-assumptions.json`. Invoke `$cost-estimate --diff HEAD` in Codex or
`/cost-estimate --diff HEAD` in Claude Code to compare the working tree with HEAD.
Install it along with the other bundled skills using `./scripts/install-skills.sh`.

```bash
laytrace preview --provider=aws-cdk --costs --cost-assumptions cost-assumptions.json
```

Both `preview` and `render` accept the file. Open **Costs → Workflows**
to price a run, one million runs, or monthly traffic. Choose 1K, 10K or 100K
active users or enter a custom count. The skill derives runs per user and
operation quantities from the application. Laytrace obtains the AWS billing
rates. Select a workflow in Costs or from a resource inspector to show only
its resources and per-run usage on the graph. Inferred connections are dashed. The
monthly project estimate includes the modeled workflows and fixed and shared
charges. **Services** groups the same estimate by AWS service as **Fixed**,
**Usage**, and **Monthly**. Usage includes shared workload such as retained
storage. Before and After use the same user count and can have separate
workload quantities. Version 1 assumption files still work. See the
[workflow JSON format](../skills/cost-estimate/references/assumptions.md).

### Optional billing overrides

Use `--costs --cost-rules costs.json` with `preview` or `render` to supply a
specific billing assumption. The file is keyed by IaC resource type. This
example uses one million S3 PUT requests per bucket.

```json
{
  "AWS::S3::Bucket": {
    "monthly": [],
    "perMillion": [
      {
        "serviceCode": "AmazonS3",
        "usageType": "Requests-Tier1",
        "unit": "Requests",
        "quantity": 1000000
      }
    ]
  }
}
```

Choose a `serviceCode` from the [AWS Price List service index](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/using-the-aws-price-list-bulk-api-fetching-price-list-files-manually.html).
Use an exact `sku` or a `usageType`, together with the AWS billing `unit`. For
ambiguous usage types, add an `operation` or exact CSV column values in
`attributes`. To use a specific catalog region, set `priceRegion`. Use
`"priceRegion": "global"` with an exact SKU for globally published offers.

A meter's `quantity` is the number of AWS billing units per resource per month
or per million incoming requests. Optionally multiply it by a numeric IaC
property with `quantityFrom`, such as `"ClusterConfig.InstanceCount"`. Use
`${Property.Path}` inside `usageType` or an attribute value to select a rate
from the actual resource configuration. Both features evaluate each snapshot
independently. **Usage assumptions** multiplies the `perMillion` quantities
for that resource. An empty metric list sets the metric to zero. An omitted
metric uses the built-in rule where available. Unmatched rates and unresolved
assumptions are marked in the report.

## Render saved infrastructure data

Use `render` for HTML or `graph` for the normalized JSON graph.
Use a new file or an existing Laytrace graph report as the output for `graph`. Graph JSON outputs and `query` share a 32 MiB limit.
Run the examples from the folder containing the input, or pass its full path. The Pulumi export command requires a configured Pulumi project and the intended active stack. If you already have an export or a saved JSON preview, pass that file directly to `render`. For CDK, point `--input` to the JSON template for the intended stack from your project's `cdk synth` output.

```bash
pulumi stack export --file stack.json
laytrace render --provider=pulumi --input stack.json --output report.html

laytrace render --provider=aws-cdk \
  --input cdk.out/MyStack.template.json --output report.html

laytrace graph --provider=aws-cdk \
  --input cdk.out/MyStack.template.json --output graph.json
```

For Terraform, use `graph` or `render` with a saved plan JSON file. To include dependencies through local values, add the detailed DOT graph from the same plan as the second `--input`. The raw plan files can contain plaintext secrets. Store them privately and review resource names and instance keys before sharing generated reports.

```bash
umask 077
terraform plan -out=tfplan
terraform show -json tfplan > plan.json
terraform graph -type=plan -plan=tfplan > dependencies.dot
laytrace render --provider=terraform \
  --input plan.json --input dependencies.dot --output report.html --graph-output graph.json
laytrace query --input graph.json --changed
```

Add `--costs` to Terraform `preview` or `render` to compare AWS costs before and after the plan. Laytrace uses the region recorded on each resource or in its ARN when available. Set `--cost-region` to control the fallback for resources whose region is unavailable.

Repeat `--input` to combine Pulumi exports or CDK templates. For Pulumi stack references, pass each file as `--input org/project/stack=FILE` using the exact target identity from `StackReference`. For CDK, use `--input STACK=FILE` to override the stack name inferred from the filename.

## Read and share reports

- **Flow** shows event triggers, invocations, and configuration references that Laytrace recognizes. All three AWS adapters recognize IoT topic rules that send records to Firehose, S3 delivery destinations and references from Step Functions definitions to Lambda and Batch. Use the legend to distinguish connection types and the inspector to see their evidence. The diagram describes IaC configuration. Observed traffic, application behavior, and permissions are outside its scope.
- **Terraform** shows recognized AWS integrations in Flow, including API Gateway methods and paths that invoke Lambda. Route labels come from API Gateway resources or an evaluated JSON or YAML OpenAPI body. When planned values are unknown during preview, Laytrace can label routes from literal endpoint maps passed to a module in root `.tf` files and Lambda tasks from local JSON Step Functions templates with direct Terraform references. The inspector identifies these declarations. Infrastructure groups resources by their nested Terraform modules. During preview, Laytrace reads local modules inside the Git repository or, without Git, the Terraform project directory. It can follow direct `each.key` and `count.index` selectors and outputs that preserve resource keys, such as `{ for k, b in aws_s3_bucket.lake : k => b.bucket }`. When planned values omit a referenced CloudFront cache or origin request policy, Laytrace can show a singleton data source declared in the plan configuration or a literal `Managed-*` lookup in local preview HCL. The connection is marked `terraform_data_declaration`. It records the declaration without verifying the policy in AWS. Saved JSON can omit selectors. Laytrace keeps broader deployment dependencies when it cannot identify an instance.
- **Infrastructure** separates repeated resource types within a service so you can inspect dependencies between groups. Select a connection to see its individual links. **Resource changes** lists resources in circular deployment dependencies for the selected snapshot, including unchanged resources. Review these links in the inspector before deploying. A cycle in recorded references warrants investigation and does not by itself establish that deployment will fail. In a preview report, use the diagram filters to switch between connections before and after the change. Pulumi preview reports contain the resources present in `steps`, and CDK previews show removed resources without their former connections.
- **Search** matches resource names, services, types, stacks, and recognized Terraform API routes, including common typos. Use the button beside the search field to narrow results by service, stack, and change status. Selecting a result opens its details on the diagram.
- **Panels** place the inspector beside the graph and Costs below it. Drag a separator or focus it and use the arrow keys to resize a panel. Maximize Costs when you need more room for estimates.
- **Coverage** depends on the provider and integration. Pulumi preview ingestion supports `same`, `create`, `update`, `delete`, and `replace` in a single document. CDK coverage excludes CloudFormation condition evaluation, resources inside nested stacks, and cross-stack links through `Fn::ImportValue`. Terraform uses recorded state dependencies for before links and configuration references for after links. Its detailed plan graph supplies dependencies for local values that the plan JSON omits.
- **Sharing** requires only the HTML file. Open it in a browser with built-in gzip support (`DecompressionStream`). The viewer unpacks locally. Graph and cost JSON remain directly readable by the VS Code extension. Raw resource inputs and outputs are excluded from reports. Resource names, property paths, and selected configuration details such as event filters can still reveal project information, so review the report before sharing it.
