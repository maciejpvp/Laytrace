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

func (a *Adapter) WithPreviewProjects(projects []PreviewProject) (*Adapter, error) {
	provider, ok := a.provider.(interface {
		WithPreviewProjects([]PreviewProject) Provider
	})
	if !ok {
		return nil, errors.New("--project is only supported for Pulumi previews")
	}
	return New(provider.WithPreviewProjects(projects)), nil
}

func (a *Adapter) WithPreviewDirectory(directory string) (*Adapter, error) {
	provider, ok := a.provider.(interface{ WithPreviewDirectory(string) Provider })
	if !ok {
		return nil, errors.New("provider does not support a preview directory")
	}
	return New(provider.WithPreviewDirectory(directory)), nil
}

func (a *Adapter) WithCDKDiffMethod(method string) (*Adapter, error) {
	provider, ok := a.provider.(interface{ WithCDKDiffMethod(string) Provider })
	if !ok {
		return nil, errors.New("provider does not support a CDK diff method")
	}
	return New(provider.WithCDKDiffMethod(method)), nil
}

func (a *Adapter) PreparePreview(inventory *cost.Inventory) Preview {
	return Preview{
		provider:  a.provider,
		stages:    a.provider.PreviewStages(inventory != nil),
		inventory: inventory,
	}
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
