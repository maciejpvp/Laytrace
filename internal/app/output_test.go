package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/graph"
)

func TestWriteGraphPreservesExistingReportWhenTooLarge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "graph.json")
	g := adapter.NewGraph()
	if err := writeGraph(path, g); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	g.Nodes = append(g.Nodes, graph.Node{ID: "node", Type: "example", Name: strings.Repeat("x", graph.MaxJSONBytes)})
	if err := writeGraph(path, g); !errors.Is(err, graph.ErrJSONSize) {
		t.Fatalf("writeGraph error = %v, want %v", err, graph.ErrJSONSize)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatalf("oversized output replaced the report: %v", err)
	}
}
