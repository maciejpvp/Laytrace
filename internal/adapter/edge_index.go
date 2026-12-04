package adapter

import (
	"slices"

	"laytrace/internal/graph"
)

type edgeKey struct {
	from, to string
	kind     graph.Kind
	state    string
}

// EdgeIndex merges evidence for edges added to one graph before normalization.
// Initialize it with make and use a separate index for each set of edges.
type EdgeIndex map[edgeKey]int

func (index EdgeIndex) Add(g *graph.Graph, from, to string, kind graph.Kind, state string, evidence graph.Evidence) {
	key := edgeKey{from, to, kind, state}
	if i, ok := index[key]; ok {
		edge := &g.Edges[i]
		if !slices.Contains(edge.Evidence, evidence) {
			edge.Evidence = append(edge.Evidence, evidence)
		}
		return
	}
	index[key] = len(g.Edges)
	g.Edges = append(g.Edges, graph.Edge{
		From: from, To: to, Kind: kind, State: state, Evidence: []graph.Evidence{evidence},
	})
}
