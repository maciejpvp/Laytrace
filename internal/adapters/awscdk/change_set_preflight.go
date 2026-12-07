package awscdk

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"laytrace/internal/adapter"
	"laytrace/internal/cost"
)

func (a Adapter) prepareChangeSet(ctx context.Context, assemblyDir string) error {
	help, err := cdkCommand(ctx, a.directory, "diff", "--help")
	if err != nil {
		return err
	}
	help.Dir = a.directory
	output, err := help.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || !strings.Contains(string(output), "--method") || !strings.Contains(string(output), "--change-set-name") {
		return errors.New("upgrade the AWS CDK CLI to a version that supports cdk diff --method=change-set and --change-set-name")
	}

	synth, err := cdkCommand(ctx, a.directory, "synth", "**", "--no-lookups", "--quiet", "--output", assemblyDir)
	if err != nil {
		return err
	}
	synth.Dir = a.directory
	var diagnostics adapter.Tail
	synth.Stderr = &diagnostics
	if err := synth.Run(); err != nil {
		return adapter.CommandError(ctx, err, "CDK synthesis", "Check that the CDK project synthesizes with lookups disabled.", awsHint(string(diagnostics)))
	}
	root, err := os.OpenRoot(assemblyDir)
	if err != nil {
		return errors.New("cannot open synthesized CDK assembly")
	}
	defer root.Close()
	sources, err := assemblySources(root.FS(), ".")
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		return errors.New("CDK synthesis produced no stack templates")
	}
	// shortcut: stack state can change after preflight, use a CDK role without DeleteStack.
	return checkDeployedStacks(ctx, sources, a.awsCommand)
}

func checkDeployedStacks(ctx context.Context, sources []source, run runAWS) error {
	for _, src := range sources {
		if len(src.account) != 12 || strings.Trim(src.account, "0123456789") != "" || !cost.ValidRegion(src.region) {
			return errors.New("change-set previews require every CDK stack to have a concrete AWS account and region")
		}
		output, _, err := run(ctx, regionArgs(src.region, "cloudformation", "describe-stacks", "--stack-name", src.stackName)...)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return errors.New("cannot verify deployed CDK stacks. Configure the AWS CLI for the stack account with cloudformation:DescribeStacks")
		}
		var response struct {
			Stacks []struct{ StackId, StackName, StackStatus string }
		}
		if json.Unmarshal(output, &response) != nil || len(response.Stacks) != 1 {
			return errors.New("cannot verify the deployed CDK stack")
		}
		stack := response.Stacks[0]
		arn := strings.SplitN(stack.StackId, ":", 6)
		if len(arn) != 6 || arn[0] != "arn" || arn[2] != "cloudformation" || arn[3] != src.region || arn[4] != src.account ||
			stack.StackName != src.stackName || !strings.HasPrefix(arn[5], "stack/"+src.stackName+"/") {
			return errors.New("AWS CLI returned a stack outside the CDK stack's account or region")
		}
		switch stack.StackStatus {
		case "CREATE_COMPLETE", "UPDATE_COMPLETE", "UPDATE_ROLLBACK_COMPLETE", "IMPORT_COMPLETE", "IMPORT_ROLLBACK_COMPLETE":
		default:
			return errors.New("change-set previews require stacks in a stable deployed state. Use template diff while deployment is in progress")
		}
	}
	return nil
}
