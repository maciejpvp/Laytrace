package pulumi

import (
	"io"

	"laytrace/internal/adapter"
	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

type Adapter struct {
	projects []adapter.PreviewProject
}

// ReadInputs builds a graph from exported stacks or preview files.
func (Adapter) ReadInputs(inputs []string, open func(string) (io.Reader, error), inventory *cost.Inventory) (graph.Graph, error) {
	sources := make([]Source, 0, len(inputs))
	for _, input := range inputs {
		stack, path := splitInput(input)
		reader, err := open(path)
		if err != nil {
			return graph.Graph{}, err
		}
		sources = append(sources, Source{Reader: reader, Stack: stack})
	}
	return readSources(inventory, sources...)
}

func splitInput(input string) (stack, path string) {
	stack, path, _ = adapter.SplitNamedInput(input, func(alias string) bool {
		_, ok := ParseStackIdentity(alias)
		return ok
	})
	return stack, path
}
