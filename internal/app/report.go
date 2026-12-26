package app

import (
	"context"
	"errors"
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
	CDKDiffMethod   string
	ChangeRulesPath string
	Provider        string
	Projects        []adapter.PreviewProject
	Targets         []PreviewTarget
	Output          string
	Offline         bool
	Sidecars        Sidecars
	Costs           CostOptions
}

// PreviewTarget selects a CDK or Terraform project directory.
type PreviewTarget struct {
	Provider  string
	Directory string
}

func (a *App) fileAdapter(providerName string) (*adapter.Adapter, error) {
	provider, err := a.provider(providerName)
	if err != nil {
		return nil, err
	}
	if provider.Adapter == nil {
		return nil, fmt.Errorf("provider %q does not support file inputs", providerName)
	}
	return provider.Adapter, nil
}

func (a *App) Graph(providerName string, inputs []string, output string) (Report, error) {
	source, err := a.fileAdapter(providerName)
	if err != nil {
		return Report{}, err
	}
	info, err := inspectOutput(output)
	if err != nil {
		return Report{}, err
	}
	g, err := source.ReadInputs(inputs, nil, info)
	if err != nil {
		return Report{}, err
	}
	if err := (jsonOutput{output, outputJSON}).checkExisting(); err != nil {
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
	source, err := a.fileAdapter(options.Provider)
	if err != nil {
		return Report{}, err
	}
	rules, err := loadChangeRules(options)
	if err != nil {
		return Report{}, err
	}
	if rules != nil {
		if options.Provider != "terraform" {
			return Report{}, errors.New("--change-rules requires a Terraform plan")
		}
		source, err = source.WithChangeRules(rules)
		if err != nil {
			return Report{}, err
		}
	}
	destinations, err := inspectReportOutputs(options.Output, options.Sidecars)
	if err != nil {
		return Report{}, err
	}
	inventory := options.Costs.inventory()
	g, err := source.ReadInputs(inputs, inventory, destinations...)
	if err != nil {
		return Report{}, err
	}
	if g.ChangeRules != nil {
		g.ChangeRules.Evaluated = []string{"Terraform"}
	}
	costs, err := a.estimateCosts(ctx, g, inventory, pricing, func() {
		a.notify("Estimating costs from public AWS prices.")
	})
	if err != nil {
		return Report{}, err
	}
	return writeReport(options.Output, options.Sidecars, g, costs, options.Offline)
}
