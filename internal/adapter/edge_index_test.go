package adapter

import (
	"reflect"
	"testing"

	"laytrace/internal/graph"
)

func TestEdgeIndexMergesEvidenceWithinEachState(t *testing.T) {
	var g graph.Graph
	index := make(EdgeIndex)
	first, second := graph.Evidence{Source: "first"}, graph.Evidence{Source: "second"}
	index.Add(&g, "source", "target", graph.DependsOn, "before", first)
	index.Add(&g, "source", "target", graph.DependsOn, "after", first)
	index.Add(&g, "source", "target", graph.DependsOn, "before", first)
	index.Add(&g, "source", "target", graph.DependsOn, "before", second)

	want := []graph.Edge{
		{From: "source", To: "target", Kind: graph.DependsOn, State: "before", Evidence: []graph.Evidence{first, second}},
		{From: "source", To: "target", Kind: graph.DependsOn, State: "after", Evidence: []graph.Evidence{first}},
	}
	if !reflect.DeepEqual(g.Edges, want) {
		t.Fatalf("edges = %+v, want %+v", g.Edges, want)
	}
}
