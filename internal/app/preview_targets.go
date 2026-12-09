package app

import (
	"errors"
	"fmt"
	"path/filepath"

	"laytrace/internal/adapter"
	"laytrace/internal/changerules"
	"laytrace/internal/cost"
)

type previewJob struct {
	preview         adapter.Preview
	inventory       *cost.Inventory
	provider, label string
}

func (a *App) preparePreviews(options ReportOptions, rules *changerules.Rules) ([]previewJob, error) {
	if rules != nil {
		hasTerraform := options.Provider == "terraform"
		for _, target := range options.Targets {
			hasTerraform = hasTerraform || target.Provider == "terraform"
		}
		if !hasTerraform {
			return nil, errors.New("--change-rules requires a Terraform preview")
		}
	}
	if method := options.CDKDiffMethod; method != "" {
		if method != "template" && method != "change-set" {
			return nil, errors.New("--cdk-diff-method requires template or change-set")
		}
		hasCDK := options.Provider == "aws-cdk"
		for _, target := range options.Targets {
			hasCDK = hasCDK || target.Provider == "aws-cdk"
		}
		if !hasCDK {
			return nil, errors.New("--cdk-diff-method requires an AWS CDK preview")
		}
	}
	var jobs []previewJob
	add := func(providerName, directory, label string, projects []adapter.PreviewProject) error {
		provider, err := a.provider(providerName)
		if err != nil {
			return err
		}
		if provider.Adapter == nil {
			return fmt.Errorf("provider %q does not support preview", providerName)
		}
		source := provider.Adapter
		if rules != nil && providerName == "terraform" {
			source, err = source.WithChangeRules(rules)
			if err != nil {
				return err
			}
		}
		config := adapter.PreviewOptions{Projects: projects, Directory: directory}
		if providerName == "aws-cdk" {
			config.CDKDiffMethod = options.CDKDiffMethod
		}
		inventory := options.Costs.inventory()
		preview, err := source.PreparePreview(config, inventory)
		if err != nil {
			return err
		}
		jobs = append(jobs, previewJob{preview, inventory, providerName, label})
		return nil
	}
	if len(options.Targets) == 0 {
		providerName := options.Provider
		if providerName == "" && len(options.Projects) > 0 {
			providerName = "pulumi"
		}
		if err := add(providerName, "", "", options.Projects); err != nil {
			return nil, err
		}
		return jobs, nil
	}
	if options.Provider != "" {
		return nil, errors.New("--target cannot be combined with --provider; use --project for Pulumi stacks")
	}
	if len(options.Projects) > 0 {
		if err := add("pulumi", "", "Pulumi", options.Projects); err != nil {
			return nil, err
		}
	}
	root, err := canonicalDirectory(".")
	if err != nil {
		return nil, errors.New("cannot resolve the report directory")
	}
	seen := map[PreviewTarget]bool{}
	for _, target := range options.Targets {
		if target.Directory == "" {
			return nil, errors.New("preview target directory must not be empty")
		}
		absolute, err := canonicalDirectory(target.Directory)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve preview target directory %q", target.Directory)
		}
		key := PreviewTarget{target.Provider, absolute}
		if seen[key] {
			return nil, fmt.Errorf("duplicate preview target %q", target.Directory)
		}
		seen[key] = true
		relative, err := filepath.Rel(root, absolute)
		if err != nil {
			relative = absolute
		}
		label := fmt.Sprintf("%s (%s)", filepath.ToSlash(relative), target.Provider)
		if err := add(target.Provider, absolute, label, nil); err != nil {
			return nil, err
		}
	}
	return jobs, nil
}

func canonicalDirectory(directory string) (string, error) {
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}

type previewNamespace struct{ label string }

func (p previewNamespace) id(id string) string { return adapter.ResourceID(p.label + "\x00" + id) }

func (p previewNamespace) stack(stack string) string {
	if stack == "" || stack == "Terraform root" {
		return p.label
	}
	return p.label + " / " + stack
}

func (p previewNamespace) appendCosts(report, project *cost.Inventory) {
	appendResources := func(output []cost.Resource, entries []cost.Resource) []cost.Resource {
		for _, resource := range entries {
			resource.ID = p.id(resource.ID)
			resource.Stack = p.stack(resource.Stack)
			output = append(output, resource)
		}
		return output
	}
	report.Before = appendResources(report.Before, project.Before)
	report.After = appendResources(report.After, project.After)
	report.Compare = report.Compare || project.Compare
	for _, issue := range project.BeforeIssues {
		report.BeforeIssues = append(report.BeforeIssues, p.label+": "+issue)
	}
}
