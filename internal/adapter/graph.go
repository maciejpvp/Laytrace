package adapter

import (
	"crypto/sha256"
	"encoding/hex"

	"laytrace/internal/graph"
)

// NewGraph starts a graph whose empty node and edge lists serialize as arrays.
func NewGraph() graph.Graph {
	return graph.Graph{SchemaVersion: 1, Nodes: []graph.Node{}, Edges: []graph.Edge{}}
}

// FinalizeGraph sorts the completed graph and validates its relationships.
func FinalizeGraph(g *graph.Graph) error {
	g.Normalize()
	return g.Validate()
}

// ResourceID hashes a provider's resource identity for use in the graph.
func ResourceID(identity string) string {
	sum := sha256.Sum256([]byte(identity))
	return hex.EncodeToString(sum[:])
}
