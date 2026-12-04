// Package adapter provides the common workflow for IaC adapters.
package adapter

import (
	"context"
	"io"

	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

// Provider builds graphs from its own file formats and CLI. A non-nil inventory
// requests billing inputs alongside the graph.
type Provider interface {
	// Readers obtained through open are valid until ReadInputs returns.
	ReadInputs(inputs []string, open func(string) (io.Reader, error), inventory *cost.Inventory) (graph.Graph, error)
	PreviewStages(includeCosts bool) []string
	// Preview calls advance synchronously before each declared stage. advance may be nil.
	Preview(ctx context.Context, advance func(), inventory *cost.Inventory) (graph.Graph, error)
}

// Adapter handles shared input and preview behavior for one provider.
type Adapter struct {
	provider Provider
}

func New(provider Provider) *Adapter {
	return &Adapter{provider: provider}
}
