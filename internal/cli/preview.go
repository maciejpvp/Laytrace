package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"laytrace/internal/adapter"
	"laytrace/internal/app"
)

const previewUsage = "Laytrace preview [--provider NAME] [--project ORG/PROJECT/STACK=DIRECTORY ...] [--target PROVIDER=DIRECTORY ...] [--cdk-diff-method template|change-set] [--output laytrace.html] [--no-open]" + offlineUsage + sidecarUsage + costUsage + changeRulesUsage

func (c *CLI) preview(args []string) error {
	flags := newFlagSet("preview")
	costs := costFlags(flags)
	changeRules := flags.String("change-rules", "", changeRulesHelp)
	providerName := flags.String("provider", "", "IaC provider")
	var cdkDiffMethod string
	flags.Func("cdk-diff-method", "AWS CDK preview method (template or change-set)", func(value string) error {
		if value != "template" && value != "change-set" {
			return errors.New("expected template or change-set")
		}
		cdkDiffMethod = value
		return nil
	})
	output := flags.String("output", "laytrace.html", "destination HTML file")
	sidecars := sidecarFlags(flags)
	offline := flags.Bool("offline", false, offlineHelp)
	noOpen := flags.Bool("no-open", false, "save without opening the browser")
	var inputs, targetInputs []string
	flags.Func("project", "Pulumi stack and project directory; repeat for multiple stacks", func(value string) error {
		inputs = append(inputs, value)
		return nil
	})
	flags.Func("target", "AWS CDK or Terraform project directory; repeat for multiple projects", func(value string) error {
		targetInputs = append(targetInputs, value)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(c.stdout, "Usage: "+previewUsage+"\nGenerates an infrastructure report for the current project without deploying.\n"+c.app.ProviderHelp())
			return nil
		}
		return errors.New("invalid flags; use preview --help")
	}
	if *output == "" || flags.NArg() != 0 {
		return errors.New("output must not be empty; positional arguments are unsupported")
	}
	var projects []adapter.PreviewProject
	for _, input := range inputs {
		stack, directory, ok := strings.Cut(input, "=")
		if !ok || stack == "" || directory == "" {
			return errors.New("--project requires ORG/PROJECT/STACK=DIRECTORY")
		}
		projects = append(projects, adapter.PreviewProject{Stack: stack, Directory: directory})
	}
	var targets []app.PreviewTarget
	for _, input := range targetInputs {
		provider, directory, ok := strings.Cut(input, "=")
		if !ok || (provider != "aws-cdk" && provider != "terraform") || directory == "" {
			return errors.New("--target requires aws-cdk=DIRECTORY or terraform=DIRECTORY")
		}
		targets = append(targets, app.PreviewTarget{Provider: provider, Directory: directory})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	report, err := c.app.Preview(ctx, app.ReportOptions{
		Provider: *providerName, Projects: projects, Targets: targets, Output: *output, Sidecars: *sidecars, Costs: *costs,
		CDKDiffMethod: cdkDiffMethod, ChangeRulesPath: *changeRules, Offline: *offline,
	})
	if report.Path != "" {
		c.reportOmittedRelations(report)
	}
	c.reportSaved(report)
	if err != nil {
		return err
	}
	if !*noOpen && openHTML(report.Path) != nil {
		fmt.Fprintln(c.stderr, "Could not open the browser; open the saved HTML manually.")
	}
	return nil
}
