package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"laytrace/internal/adapter"
	"laytrace/internal/graph"
)

const MockTopologyDeprecated = "The mock-topology command is deprecated."

func (a *App) Preview(ctx context.Context, options ReportOptions) (Report, error) {
	rules, err := loadChangeRules(options)
	if err != nil {
		return Report{}, err
	}
	previews, err := a.preparePreviews(options, rules)
	if err != nil {
		return Report{}, err
	}
	inventory := options.Costs.inventory()
	total := 2 // Validate inputs and save outputs.
	for _, job := range previews {
		total += job.preview.StageCount()
	}
	if inventory != nil {
		total++
	}
	step := 0
	start := func(message string) {
		step++
		a.notify(fmt.Sprintf("[%d/%d] %s", step, total, message))
	}
	start("Checking report inputs and output paths")
	pricing, err := loadCosts(options)
	if err != nil {
		return Report{}, err
	}
	path, err := filepath.Abs(options.Output)
	if err != nil {
		return Report{}, errors.New("cannot resolve output path")
	}
	if filepath.Ext(path) != ".html" {
		return Report{}, errors.New("preview output must have an .html extension")
	}
	if err := checkGeneratedOutputs(path, options.Sidecars); err != nil {
		return Report{}, err
	}

	g := adapter.NewGraph()
	g.PreviewProvider = "mixed"
	g.ChangeRules = rules.Report()
	for _, job := range previews {
		report, err := job.preview.Run(ctx, func(message string) {
			if job.label != "" {
				message = job.label + " · " + message
			}
			start(message)
		})
		if err != nil {
			if job.label != "" {
				err = fmt.Errorf("%s: %w", job.label, err)
			}
			return Report{}, err
		}
		if len(previews) == 1 {
			g, inventory = report, job.inventory
			g.PreviewProvider = job.provider
			if g.ChangeRules != nil && len(g.ChangeRules.Evaluated) == 0 && len(g.ChangeRules.Skipped) == 0 {
				label := job.label
				if label == "" {
					label = job.provider
					switch job.provider {
					case "pulumi":
						label = "Pulumi"
					case "aws-cdk":
						label = "AWS CDK"
					case "terraform":
						label = "Terraform"
					}
				}
				g.ChangeRules.Evaluated = []string{label}
			}
			break
		}
		if err := report.Validate(); err != nil {
			return Report{}, fmt.Errorf("%s: %w", job.label, err)
		}
		namespace := appendPreviewGraph(&g, report, job)
		if g.ChangeRules != nil {
			if report.ChangeRules == nil {
				g.ChangeRules.Skipped = append(g.ChangeRules.Skipped, job.label)
			} else {
				projectRules := report.ChangeRules
				if len(projectRules.Evaluated) == 0 && len(projectRules.Skipped) == 0 {
					g.ChangeRules.Evaluated = append(g.ChangeRules.Evaluated, job.label)
				}
				for _, stack := range projectRules.Evaluated {
					g.ChangeRules.Evaluated = append(g.ChangeRules.Evaluated, namespace.stack(stack))
				}
				for _, stack := range projectRules.Skipped {
					g.ChangeRules.Skipped = append(g.ChangeRules.Skipped, namespace.stack(stack))
				}
				for i, rule := range projectRules.Rules {
					g.ChangeRules.Rules[i].Unavailable += rule.Unavailable
				}
			}
		}
		if inventory != nil {
			namespace.appendCosts(inventory, job.inventory)
		}
	}
	if len(previews) > 1 {
		g.Normalize()
	}
	if inventory != nil {
		if len(inventory.BeforeIssues) > 0 {
			a.notify("Warning: some deployed cost data is unavailable. See the report for details.")
		}
		start("Estimating costs from public AWS prices")
	}
	costs, err := a.estimateCosts(ctx, g, inventory, pricing, nil)
	if err != nil {
		return Report{}, err
	}
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	start("Saving the report and requested outputs")
	if _, err := inspectReportOutputs(path, options.Sidecars); err != nil {
		return Report{}, err
	}
	return writeReport(path, options.Sidecars, g, costs, options.Offline)
}

func appendPreviewGraph(report *graph.Graph, project graph.Graph, job previewJob) previewNamespace {
	namespace := previewNamespace{job.label}
	if project.CDKDiffMethod != "" {
		report.CDKDiffMethod = project.CDKDiffMethod
	}
	for _, node := range project.Nodes {
		node.ID = namespace.id(node.ID)
		node.Stack = namespace.stack(node.Stack)
		report.Nodes = append(report.Nodes, node)
	}
	for _, edge := range project.Edges {
		edge.From, edge.To = namespace.id(edge.From), namespace.id(edge.To)
		if job.provider == "aws-cdk" && edge.State == "" {
			edge.State = "after"
		}
		edge.Evidence = slices.Clone(edge.Evidence)
		for i, evidence := range edge.Evidence {
			if evidence.Resource != "" {
				edge.Evidence[i].Resource = namespace.id(evidence.Resource)
			}
		}
		report.Edges = append(report.Edges, edge)
	}
	report.OmittedRelations += project.OmittedRelations
	return namespace
}

func (a *App) MockTopology(ctx context.Context, providerName string, projects []string, output string, offline bool) (Report, error) {
	provider, err := a.provider(providerName)
	if err != nil {
		return Report{}, err
	}
	if provider.MockTopology == nil {
		return Report{}, fmt.Errorf("provider %q does not support mock-topology", providerName)
	}
	a.notify(MockTopologyDeprecated)
	if err := checkGeneratedOutputs(output, Sidecars{}); err != nil {
		return Report{}, err
	}
	a.notify("Simulating trusted Go project code with test mocks; first build may take several minutes.")
	g, err := provider.MockTopology(ctx, projects, output)
	if err != nil {
		return Report{}, err
	}
	if _, err := inspectReportOutputs(output, Sidecars{}); err != nil {
		return Report{}, err
	}
	return writeReport(output, Sidecars{}, g, nil, offline)
}

func checkGeneratedOutputs(output string, sidecars Sidecars) error {
	if _, err := inspectReportOutputs(output, sidecars); err != nil {
		return err
	}
	return checkSidecars(sidecars)
}
