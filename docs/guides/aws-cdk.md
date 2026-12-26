# Review an AWS CDK diff before deploying

Laytrace combines the resource changes reported by `cdk diff` with an interactive diagram of the proposed CloudFormation stack. Inspect new dependencies and review deletes, replacements, and possible replacements before running `cdk deploy`.

## Review a live AWS CDK app

```sh
laytrace preview --provider=aws-cdk --no-open \
  --output review.html --graph-output review.json
laytrace query --input review.json --change replace
```

Run from your configured CDK app with its dependencies and AWS credentials. Laytrace prefers the project-local CDK CLI, then checks `PATH`. It runs `cdk diff` with context lookups disabled and reads the synthesized CloudFormation templates from the cloud assembly. The default template diff needs CloudFormation read access. **May replace** is a template-based possibility and is included in the replacement query.

For a deployed stack in a stable state, add `--cdk-diff-method=change-set` to request CloudFormation's replacement classification. This requires a compatible CDK CLI, the AWS CLI, and additional permissions. CDK can publish assets and creates a temporary change set in this mode. Check the [change-set requirements and cleanup behavior](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#preview-planned-changes) before running it.

## Render a synthesized template offline

From a checkout of the [Laytrace repository](https://github.com/maciejpvp/Laytrace), run these commands with the [Laytrace CLI installed](https://github.com/maciejpvp/Laytrace/blob/main/docs/INSTALL.md#standalone-cli). The example needs neither the CDK CLI nor an AWS account. Use fresh output filenames.

```sh
laytrace render --offline --provider=aws-cdk \
  --input testdata/awscdk/Example.template.json \
  --output cdk-architecture.html --graph-output cdk-architecture.json
laytrace query --input cdk-architecture.json --summary
```

Open the HTML and use **Infrastructure** to inspect resources and links recorded in the template. The graph summary reports 11 unclassified nodes because the template is a snapshot. Use a live preview to classify deployment changes.

## Coverage and field comparisons

The graph uses explicit `DependsOn`, resolvable template references such as `Ref`, `Fn::GetAtt`, and `Fn::Sub`, and recognized AWS integration links. Removed resources appear in the change list without their former connections. Coverage excludes nested stack contents, condition evaluation, and cross-stack links through `Fn::ImportValue`.

For live previews, [change rules](https://github.com/maciejpvp/Laytrace/blob/main/docs/USAGE.md#highlight-changes-to-resource-fields) can flag selected property changes by comparing synthesized properties to the deployed template. This requires the AWS CLI and `cloudformation:GetTemplate` permission. Opt-in before and after values are limited to literal resource tags. Use `cdk diff` for the full property comparison.
