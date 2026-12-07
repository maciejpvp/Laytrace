package app

import (
	"context"
	"fmt"

	"laytrace/internal/adapter"
)

// Report includes any files written before a later sidecar failed.
type Report struct {
	Path             string
	GraphPath        string
	CostPath         string
	OmittedRelations int
}

// Sidecars are optional machine-readable outputs built from the HTML report data.
type Sidecars struct {
	Graph string
	Cost  string
}

type ReportOptions struct {
	CDKDiffMethod string
	Provider      string
	Projects      []adapter.PreviewProject
	Targets       []PreviewTarget
	Output        string
	Sidecars      Sidecars
	Costs         CostOptions
}

// PreviewTarget selects a CDK or Terraform project directory.
type PreviewTarget struct {
	Provider  string
	Directory string
}

func (a *App) Graph(providerName string, inputs []string, output string) (Report, error) {
	provider, err := a.provider(providerName)
	if err != nil {
		return Report{}, err
	}
	if provider.Adapter == nil {
		return Report{}, fmt.Errorf("provider %q does not support file inputs", providerName)
	}
	info, err := inspectOutput(output)
	if err != nil {
		return Report{}, err
	}
	g, err := provider.Adapter.ReadInputs(inputs, nil, info)
	if err != nil {
		return Report{}, err
	}
	if err := checkSidecar(output, outputJSON); err != nil {
		return Report{}, err
	}
	if err := writeGraph(output, g); err != nil {
		return Report{}, err
	}
	return Report{Path: output, OmittedRelations: g.OmittedRelations}, nil
}

func (a *App) Render(ctx context.Context, inputs []string, options ReportOptions) (Report, error) {
	pricing, err := loadCosts(options)
	if err != nil {
		return Report{}, err
	}
	provider, err := a.provider(options.Provider)
	if err != nil {
		return Report{}, err
	}
	if provider.Adapter == nil {
		return Report{}, fmt.Errorf("provider %q does not support file inputs", options.Provider)
	}
	destinations, err := inspectReportOutputs(options.Output, options.Sidecars)
	if err != nil {
		return Report{}, err
	}
	inventory := options.Costs.inventory()
	g, err := provider.Adapter.ReadInputs(inputs, inventory, destinations...)
	if err != nil {
		return Report{}, err
	}
	costs, err := a.estimateCosts(ctx, g, inventory, pricing, func() {
		a.notify("Estimating costs from public AWS prices.")
	})
	if err != nil {
		return Report{}, err
	}
	return writeReport(options.Output, options.Sidecars, g, costs)
}
