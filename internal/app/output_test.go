package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/cost"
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

func TestWriteReportKeepsEarlierOutputsWhenSidecarFails(t *testing.T) {
	dir := t.TempDir()
	html := filepath.Join(dir, "report.html")
	graphFile := filepath.Join(dir, "graph.json")
	costFile := filepath.Join(dir, "missing", "cost.json")
	got, err := writeReport(html, Sidecars{Graph: graphFile, Cost: costFile},
		adapter.NewGraph(), &cost.Report{}, false)
	if err == nil || !strings.HasPrefix(err.Error(), "cannot save cost data:") {
		t.Fatalf("writeReport error = %v, want cost write failure", err)
	}
	if want := (Report{Path: html, GraphPath: graphFile}); got != want {
		t.Fatalf("saved outputs = %+v, want %+v", got, want)
	}
	for _, path := range []string{html, graphFile} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("earlier output %s is missing: %v", path, err)
		}
	}
	if _, err := os.Stat(costFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failed output %s still exists: %v", costFile, err)
	}
}
