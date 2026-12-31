## Using Laytrace

For application diagrams and code changes, use the `laytrace-diagram` skill and follow **Draw an application or process** below. For infrastructure reviews and AWS cost estimates, run commands from the affected IaC project directory. These examples use `laytrace` from a package or release archive. If installed from source, use `Laytrace`. If the CLI is unavailable, report that briefly and continue the rest of the task where possible. [Laytrace installation guide](https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md)

### Choose the command

| Task | Command | Input |
| --- | --- | --- |
| Review planned changes in HTML | `laytrace preview --provider NAME --no-open --output report.html --graph-output graph.json` | A configured IaC project |
| Generate HTML from existing data | `laytrace render --provider NAME --input FILE --output report.html --graph-output graph.json` | A current export, template, or supported saved preview |
| Export a graph | `laytrace graph --provider NAME --input FILE --output graph.json` | The same saved inputs as `render` |
| Summarize a change or inspect a resource | `laytrace query --input graph.json --summary` or `laytrace query --input graph.json --name RESOURCE` | Laytrace graph JSON |

Use `--provider pulumi` for `Pulumi.yaml` or `Pulumi.yml`, `--provider aws-cdk` for `cdk.json`, and `--provider terraform` for `.tf` or `.tf.json` configuration. Identify the intended project and stack or workspace before running a preview. Pulumi compares against the active stack's saved state. CDK compares against the deployed CloudFormation template and estimates replacements from the template diff. Terraform plans against its selected workspace. Preview can execute project code and require configured provider access. It performs no deployment.

For file-based input, Pulumi accepts stack exports and a single JSON preview document with `steps`. CDK accepts synthesized CloudFormation templates in JSON. Terraform accepts a saved plan exported with `terraform show -json` and an optional second input from `terraform graph -type=plan -plan=FILE` for dependencies through local values. Call `render` and `graph` directly on trustworthy, current artifacts when preview is unavailable. Describe an export or synthesized template as a snapshot. Saved Pulumi previews and Terraform plans can show planned changes.

### Draw an application or process

For a system diagram, focused data flow or proposed design, use `$laytrace-diagram` in Codex or `/laytrace-diagram` in Claude Code. Read the relevant code and tests, generate the report with the CLI and link it for the user. For follow-up requests, revise the previous diagram and regenerate the requested views. No provider or deployment is required. For example, trace a desktop editor's save request through IPC to the local filesystem and the reply back to the editor.

For “implement X, then show the changes in Laytrace”, capture the relevant starting state before editing. Compare against that baseline, exclude unrelated local work and annotate the affected components and calls with `change` as in the [migration example](https://github.com/maciejpvp/Laytrace/blob/main/docs/examples/changes.json).

Follow the [diagram skill](https://github.com/maciejpvp/Laytrace/blob/main/skills/laytrace-diagram/SKILL.md). Check `laytrace knowledge status` before using project knowledge. Ask once on unknown preference and run `knowledge check` on enabled requests. Capture the baseline before editing. Check `laytrace diagram --list-icons` and use the [v2 catalog](https://github.com/maciejpvp/Laytrace/blob/main/docs/examples/architecture-v2.json) for application, environment, module and process views. Verify directions, exceptions and source locations against active code and configuration. Omit secrets. V1 documents such as the desktop example remain supported.

For an API or code trace, follow the [Payment API example](https://github.com/maciejpvp/Laytrace/blob/main/docs/examples/payment-api.json). Define a handler and its contract on the destination node once. Reference it with `details.targetFunction` and reuse the connection by ID in workflows. Add `internals` when the user needs a separate diagram inside a component. Mark inferred behavior and proposed code explicitly.

```sh
laytrace diagram architecture.json -o architecture.html
laytrace snapshot architecture.html -o overview.png
laytrace snapshot architecture.html --view workflow:auth -o auth.png
```

Use a returned v2 selector with `--view` or a workflow ID with `--workflow`. Inspect and link the editable JSON, offline HTML and requested PNGs. If local Chromium is unavailable, keep the generated files and explain the PNG dependency.

### Report the effect of a change

1. After editing IaC, use the `infra-report` skill if installed or follow these steps directly. Create a fresh output directory and pass paths in that directory to `--output` and `--graph-output`.
2. Run the relevant command above. Use `--graph-output` to save HTML and its normalized graph from the same run. By default, opening the HTML loads the viewer from a version-pinned CDN. Add `--offline` to `preview` or `render` when the report must open without internet access.
3. Start with `query --summary`, then use `--changed` or `--change replace` and `--change delete` to find material changes. Summarize up to three with resource names and the comparison baseline. Treat replacements and deletions as planned operations. Distinguish triggers, configuration references, and deployment dependencies. Report missing topology as a coverage limit.
4. Link to the saved HTML using its absolute path. If a requested JSON output failed, link the HTML if it was saved and report the failed output. If no current report exists, report the blocker. Keep local artifacts out of commits unless the user asks to include them.

### Query a graph

Call the CLI directly. Each invocation reads a saved Laytrace graph of up to 32 MiB, prints matching results as JSON, and exits.

```sh
laytrace query --input graph.json --summary
laytrace query --input graph.json --changed --limit 5
laytrace query --input graph.json --search uploads
laytrace query --input graph.json --name UploadsQueue
```

The summary includes counts by change status. `unclassified` means the resource has no change status in the input. Use `--search` for case-insensitive text in names, types, stacks, or services, and `--stack` or `--type` to narrow results. Use the result's `nextOffset` with `--offset` for the next page.

`--change replace` includes possible CDK replacements. Report resources with `mayReplace: true` as possible replacements. They remain updates in `changeCounts` and appear separately in `possibleReplacements`.

Resources with `retained: true` leave management and are kept in the provider. They remain deletes in `changeCounts` and appear separately in `retainedRemovals`.

A single match includes direct relationships, their direction, and evidence. Use `--id` for a specific match, then follow the relevant `from` or `to` IDs to inspect the next hop. Set `--relation-offset` to the result's `nextRelationOffset` to read more edges for that resource. Check `coverage` and `omittedRelations` before drawing conclusions. CDK preview relationships describe the target template and cover only the after state.

### Write change rules for the user

Use `--change-rules` when the user wants a preview to highlight changes to specific resource fields. A rule flags a transition in the plan. A resource that already has the target value and keeps it produces no match.

1. **Identify the affected resources.** Use the intended project and stack or workspace. Copy the exact, case-sensitive resource type from the source artifact or the graph's `nodes[].type`. A rule applies to every changed resource of that type in the selected preview. If the user names one bucket, call out that type-wide scope before presenting the rule. To cover different types or providers, give each rule its own ID.
2. **Verify the field path.** Inspect the provider data or the project's IaC for the actual keys and value types. For Terraform, find the resource in `resource_changes` and inspect `change.before` and `change.after`. For Pulumi, look at `oldState.inputs` and `newState.inputs` in the preview steps. To flag a change to the Pulumi AWS provider's default tag, target `pulumi:providers:aws` and use `["defaultTags", "tags", "Backup"]`. For AWS CDK, use the logical resource's CloudFormation `Properties`. Paths start inside those objects. Write one string per key and keep dots inside a key literal. For example, `["tags", "ops.backup"]` selects one tag. Array indices, wildcards, and dotted path strings are unsupported. CDK's `Tags` list is addressed by tag key.
3. **Choose the condition the user described.** Use `"changed": true` for any addition, removal, or change at the path. Use `"becomes": VALUE` for a transition to a specific string, number, boolean, or explicit `null`. Write one rule per target value and preserve the JSON type. For example, use `7` for numeric retention days. An absent key and an explicit `null` are distinct. Rules also evaluate planned creates and deletes where the provider supplies the required state.
4. **Save a usable rules file.** Write a single JSON array, up to 1 MiB, with `id`, `message`, `resourceType`, `path`, and exactly one condition per object. Laytrace rejects unknown fields. Use short, stable IDs and messages that tell the user what happened. When editing a file, keep unrelated rules and their order. Optional `color` accepts `#RGB` or `#RRGGBB`. For creates and updates, the first matching rule with a color wins. Deletions and replacements use red. Leave `showValues` off by default. If requested, it writes available scalar values into the HTML and graph JSON. In CDK it works only for literal tag values.

#### Example rules file

For “flag buckets whose `Backup` tag changes to `full`,” use the entry for each provider in the user's preview. Terraform's `tags_all` includes tags inherited from the AWS provider's `default_tags`. Use `tags` for tags set directly on the resource. In Pulumi, use `tagsAll` to check effective AWS tags when the preview exposes them in both resource states. For CDK, check that the tag appears in the resource template. Replace example types and paths with the actual ones. For instance, a Pulumi project may use `aws:s3/bucket:Bucket` in place of `aws:s3/bucketV2:BucketV2`. [Provider coverage for inherited tags](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#highlight-changes-to-resource-fields)

```json
[
  {
    "id": "terraform-s3-full-backup",
    "message": "Terraform bucket enabled full backup",
    "resourceType": "aws_s3_bucket",
    "path": ["tags_all", "Backup"],
    "becomes": "full"
  },
  {
    "id": "pulumi-s3-full-backup",
    "message": "Pulumi bucket enabled full backup",
    "resourceType": "aws:s3/bucketV2:BucketV2",
    "path": ["tags", "Backup"],
    "becomes": "full"
  },
  {
    "id": "cdk-s3-full-backup",
    "message": "CDK bucket enabled full backup",
    "resourceType": "AWS::S3::Bucket",
    "path": ["Tags", "Backup"],
    "becomes": "full"
  }
]
```

#### Verify the rules and report the result

Run a preview for the intended target with fresh output paths. The following example assumes `rules.json` is in the current Terraform project. Use `pulumi` or `aws-cdk` for those projects. For a saved Terraform plan, `render --provider terraform --input plan.json` also accepts `--change-rules`.

```sh
review_dir="$(mktemp -d)"
laytrace preview --provider terraform --no-open --change-rules rules.json \
  --output "$review_dir/report.html" --graph-output "$review_dir/graph.json" &&
jq '{
  coverage: .changeRules,
  results: [.nodes[] | select(.changeRuleMatches or .changeRuleUnavailable)
    | {name, stack, type, changeRuleMatches, changeRuleUnavailable}]
}' "$review_dir/graph.json"
```

Check `changeRuleMatches` for verified hits and `changeRuleUnavailable` for cases Laytrace could not evaluate. Open **Resource changes** in the HTML to filter by rule and inspect a matching resource. If nothing matched, check that the preview contains changed resources of the exact type and that the path and target value agree with the provider data. Unknown values, masked secrets, unresolved CloudFormation references, and unreadable deployed templates can leave part of the preview unevaluated. Keep raw provider artifacts private because they can contain sensitive data.

Link the finished rules file and, if generated, the HTML report. Tell the user what will trigger each rule and whether the preview verified a match. If preview access is unavailable, state which types or paths were inferred from project code and which results still need verification.

### Estimate costs when requested

Use `--costs` with `preview` or `render` for AWS catalog pricing. When workload depends on application behavior, use the `cost-estimate` skill if installed to produce `cost-assumptions.json`, or use assumptions supplied by the user. Cite code or measurements for usage quantities and record unknowns. Pass the file to Laytrace so it can resolve resources and prices.

```sh
laytrace preview --provider=pulumi --no-open --costs \
  --cost-assumptions cost-assumptions.json --output report.html \
  --graph-output graph.json --cost-output costs.json
```

Use `--cost-output` with `--costs` to inspect the same rates, modeled quantities, workflow assumptions, and missing cost dimensions as the HTML. The HTML calculates interactive scenario totals. For a cost comparison, distinguish usage assumptions and Git revisions from the infrastructure preview baseline. State whether totals are partial and which important charges remain unresolved.
