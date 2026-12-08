package adapter

import (
	"context"
	"errors"

	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

// Preview holds the provider stages for one preview run.
type Preview struct {
	provider  Provider
	stages    []string
	inventory *cost.Inventory
}

// PreviewProject selects a stack and the directory that contains its program.
type PreviewProject struct {
	Stack     string
	Directory string
}

type PreviewOptions struct {
	Projects      []PreviewProject
	Directory     string
	CDKDiffMethod string
}

func (a *Adapter) PreparePreview(options PreviewOptions, inventory *cost.Inventory) (Preview, error) {
	provider := a.provider
	if len(options.Projects) > 0 {
		configured, ok := provider.(interface {
			WithPreviewProjects([]PreviewProject) Provider
		})
		if !ok {
			return Preview{}, errors.New("--project is only supported for Pulumi previews")
		}
		provider = configured.WithPreviewProjects(options.Projects)
	} else if options.Directory != "" {
		configured, ok := provider.(interface{ WithPreviewDirectory(string) Provider })
		if !ok {
			return Preview{}, errors.New("provider does not support a preview directory")
		}
		provider = configured.WithPreviewDirectory(options.Directory)
	}
	if options.CDKDiffMethod != "" {
		configured, ok := provider.(interface{ WithCDKDiffMethod(string) Provider })
		if !ok {
			return Preview{}, errors.New("provider does not support a CDK diff method")
		}
		provider = configured.WithCDKDiffMethod(options.CDKDiffMethod)
	}
	return Preview{
		provider:  provider,
		stages:    provider.PreviewStages(inventory != nil),
		inventory: inventory,
	}, nil
}

func (p Preview) StageCount() int {
	return len(p.stages)
}

// Run executes the provider and checks that it follows the declared stages.
func (p Preview) Run(ctx context.Context, start func(string)) (graph.Graph, error) {
	if err := ctx.Err(); err != nil {
		return graph.Graph{}, err
	}
	step := 0
	g, err := p.provider.Preview(ctx, func() {
		if step < len(p.stages) && start != nil {
			start(p.stages[step])
		}
		step++
	}, p.inventory)
	if err != nil {
		return graph.Graph{}, err
	}
	if err := ctx.Err(); err != nil {
		return graph.Graph{}, err
	}
	if step != len(p.stages) {
		return graph.Graph{}, errors.New("adapter did not follow its declared preview stages")
	}
	return g, nil
}

// Advance starts the next preview stage when progress is being tracked.
func Advance(advance func()) {
	if advance != nil {
		advance()
	}
}
