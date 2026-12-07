package awscdk

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"laytrace/internal/adapter"
	"laytrace/internal/cost"
	"laytrace/internal/fileio"
	"laytrace/internal/graph"
)

func (Adapter) PreviewStages(includeCosts bool) []string {
	stages := []string{
		"Checking the AWS CDK project and CLI",
		"Running CDK diff to synthesize and compare CloudFormation templates",
		"Reading CDK templates and building the resource graph",
	}
	if includeCosts {
		stages = append(stages, "Reading deployed CloudFormation templates for cost comparison")
	}
	return stages
}

// Preview compares synthesized CDK stacks with their deployed templates.
func (a Adapter) WithPreviewDirectory(directory string) adapter.Provider {
	a.directory = directory
	return a
}

func (a Adapter) WithCDKDiffMethod(method string) adapter.Provider {
	a.diffMethod = method
	return a
}

func (a Adapter) Preview(ctx context.Context, advance func(), inventory *cost.Inventory) (graph.Graph, error) {
	adapter.Advance(advance)
	if _, err := fileio.StatRegular(filepath.Join(a.directory, "cdk.json")); err != nil {
		return graph.Graph{}, errors.New("run preview from an AWS CDK project directory containing cdk.json")
	}
	assemblyDir, err := os.MkdirTemp("", "laytrace-cdk-")
	if err != nil {
		return graph.Graph{}, errors.New("cannot create temporary CDK assembly directory")
	}
	defer os.RemoveAll(assemblyDir)

	ctx, cancel := context.WithTimeout(ctx, adapter.PreviewTimeout)
	defer cancel()
	method := a.diffMethod
	if method == "" {
		method = "template"
	}
	args := []string{"diff", "**", "--no-lookups", "--no-change-set",
		"--strict", "--no-quiet", "--no-fail", "--no-security-only", "--output", assemblyDir}
	var changeSetName string
	commandContext := ctx
	if method == "change-set" {
		if err := a.prepareChangeSet(ctx, assemblyDir); err != nil {
			return graph.Graph{}, err
		}
		changeSetName = "laytrace-diff-" + rand.Text()
		args[3] = "--method=change-set"
		args = append(args, "--change-set-name="+changeSetName, "--app", assemblyDir)
		commandContext = context.WithoutCancel(ctx)
	}
	cmd, err := cdkCommand(commandContext, a.directory, args...)
	if err != nil {
		return graph.Graph{}, err
	}
	cmd.Dir = a.directory
	adapter.Advance(advance)
	// CDK and project diagnostics may contain secrets.
	var diff []byte
	if changeSetName == "" {
		diff, err = cmd.CombinedOutput()
	} else {
		diff, err = runChangeSetCommand(ctx, cmd, changeSetCleanupGrace)
	}
	if err != nil || ctx.Err() != nil {
		hint := awsHint(string(diff))
		if changeSetName != "" && (hint == "" || strings.Contains(hint, "identity")) {
			hint = "Check that the CDK deploy role can create and delete CloudFormation change sets."
		}
		retry := "Run cdk diff \"**\" --no-lookups --no-change-set in the project folder to check the provider diagnostics."
		if changeSetName != "" && ctx.Err() != nil {
			retry = "The report was not saved."
		}
		failure := adapter.CommandError(ctx, err, "CDK diff", retry, hint)
		if changeSetName != "" && err != nil && cmd.Process != nil {
			failure = fmt.Errorf("%w CloudFormation cleanup could not be confirmed. Check for change set %s.", failure, changeSetName)
		}
		return graph.Graph{}, failure
	}

	adapter.Advance(advance)
	root, err := os.OpenRoot(assemblyDir)
	if err != nil {
		return graph.Graph{}, errors.New("cannot open synthesized CDK assembly")
	}
	defer root.Close()
	assembly := root.FS()
	sources, err := assemblySources(assembly, ".")
	if err != nil {
		return graph.Graph{}, err
	}
	if len(sources) == 0 {
		return graph.Graph{}, errors.New("CDK synthesis produced no stack templates")
	}
	g, err := readSources(sources, func(path string) (io.Reader, error) {
		data, err := readAssemblyFile(assembly, path)
		return bytes.NewReader(data), err
	}, inventory)
	if err != nil {
		return graph.Graph{}, err
	}
	g.CDKDiffMethod = method
	if err := applyDiff(&g, sources, string(diff)); err != nil {
		return graph.Graph{}, fmt.Errorf("%w; run cdk diff \"**\" --no-lookups --no-change-set to check diagnostics", err)
	}
	if inventory != nil {
		adapter.Advance(advance)
		collectDeployedCosts(ctx, sources, inventory, a.awsCommand)
	}
	return g, nil
}

func awsHint(diagnostics string) string {
	switch {
	case strings.Contains(diagnostics, "ExpiredToken"):
		return "Refresh the expired AWS credentials for the CDK stack's account and region."
	case strings.Contains(diagnostics, "Unable to locate credentials"),
		strings.Contains(diagnostics, "but no credentials have been configured"):
		return "Configure AWS credentials for the CDK stack's account and region."
	case strings.Contains(diagnostics, "AccessDenied"), strings.Contains(diagnostics, "is not authorized to perform"):
		return "Check that the AWS identity can read CloudFormation templates for the CDK stack."
	default:
		return ""
	}
}

func cdkCommand(ctx context.Context, directory string, args ...string) (*exec.Cmd, error) {
	cdk, err := exec.LookPath(filepath.Join(directory, "node_modules", ".bin", "cdk"))
	if err != nil {
		cdk, err = exec.LookPath("cdk")
		if err != nil {
			return nil, errors.New("AWS CDK CLI not found; install the project dependencies or put cdk on PATH")
		}
	}
	if runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(cdk), ".cmd") {
		// npm installs a batch shim on Windows. Run its CDK entry point through Node directly.
		dir := filepath.Dir(cdk)
		if filepath.Base(dir) == ".bin" {
			dir = filepath.Dir(filepath.Dir(dir))
		}
		entry := filepath.Join(dir, "node_modules", "aws-cdk", "bin", "cdk")
		if _, err := fileio.StatRegular(entry); err != nil {
			return nil, errors.New("cannot find the npm-installed AWS CDK CLI entry point")
		}
		node, err := exec.LookPath("node.exe")
		if err != nil {
			return nil, errors.New("Node.js not found; put node.exe on PATH")
		}
		return adapter.CommandContext(ctx, node, append([]string{entry}, args...)...), nil
	}
	return adapter.CommandContext(ctx, cdk, args...), nil
}
