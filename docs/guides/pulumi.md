# Review a Pulumi preview as an interactive architecture diagram

Laytrace shows planned Pulumi resource changes, deployment dependencies, and recognized AWS event flows in one report. Review the selected stack before running `pulumi up`, or include several stacks to follow their references.

## Render a sample preview offline

From a checkout of the [Laytrace repository](https://github.com/maciejpvp/Laytrace), run these commands with the [Laytrace CLI installed](https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md#standalone-cli). The saved JSON preview needs neither Pulumi nor cloud credentials. Use fresh output filenames.

```sh
laytrace render --offline --provider=pulumi \
  --input docs/examples/image-pipeline.preview.json \
  --output image-review.html --graph-output image-review.json
laytrace query --input image-review.json --changed
```

The sample updates the `ResizeImage` Lambda and creates `UploadEvents`, `ResizeTrigger`, and `ResizeLogs`. Open the report and use **Flow** to follow the S3 event notification to the SQS queue and the new event source mapping to the Lambda. Switch between **Before** and **After** to see how that event path changes. In **Infrastructure**, select the Lambda to see its dependencies, including the IAM role, when recorded in the preview.

## Review a live stack

```sh
laytrace preview --provider=pulumi --no-open \
  --output review.html --graph-output review.json
```

Run from a configured Pulumi project with the intended active stack, backend access, project dependencies, and provider credentials. Laytrace reads the JSON steps from `pulumi preview --json --show-sames --non-interactive --refresh=true --show-replacement-steps`. Live previews can execute project code and read cloud state.

Use [the multi-stack workflow](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#preview-several-pulumi-stacks-together) to review several stacks together. Relationships come from recorded dependencies, property dependencies, and recognized configuration links. A `StackReference` links to its target when that stack is included, and a dependent preview reads the last deployed outputs of the target stack.

## Coverage and replacement semantics

- Preview reports use the resources present in the preview's `steps`. A v3 stack export can also be rendered offline as an architecture snapshot.
- Replacements are grouped into a resource-level change. The inspector shows the replacement order and trigger paths when available. Resources kept by the provider on removal appear as **Retain**.
- In a live preview, [change rules](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#highlight-changes-to-resource-fields) can compare selected resource inputs and effective AWS tags. Opt in to display safe scalar values with `showValues`. Use the original preview for the full input diff.
