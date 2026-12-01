package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"laytrace/internal/graph"
)

func TestTerraformReports(t *testing.T) {
	dir := t.TempDir()
	htmlPath := filepath.Join(dir, "report.html")
	sidecarPath := filepath.Join(dir, "render.json")
	graphPath := filepath.Join(dir, "graph.json")
	const fixture = "../../testdata/terraform/shop.plan.json"
	const secret = "CANARY_TERRAFORM_SECRET"
	t.Setenv("LAYTRACE_TEST_PROCESS", "1")

	run := func(args ...string) ([]byte, error) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), os.Args[0], append([]string{"-test.run=^TestLaytraceProcess$", "--"}, args...)...)
		out, err := cmd.CombinedOutput()
		if bytes.Contains(out, []byte(secret)) {
			t.Fatal("Terraform diagnostics exposed a resource value")
		}
		return out, err
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(secret)) {
			t.Fatal("Terraform report exposed a resource value")
		}
		return data
	}

	for _, args := range [][]string{
		{"graph", "--provider=terraform", "--input", fixture, "--output", graphPath},
		{"render", "--provider=terraform", "--input", fixture, "--output", htmlPath, "--graph-output", sidecarPath},
	} {
		if output, err := run(args...); err != nil {
			t.Fatalf("%s: %v: %s", args[0], err, output)
		}
	}
	if !bytes.Equal(read(graphPath), read(sidecarPath)) {
		t.Fatal("standalone graph and render sidecar differ")
	}
	_, embedded, _ := bytes.Cut(read(htmlPath), []byte(`<script id="laytrace-data" type="application/json">`))
	embedded, _, _ = bytes.Cut(embedded, []byte("</script>"))
	var htmlGraph, jsonGraph graph.Graph
	if json.Unmarshal(embedded, &htmlGraph) != nil || json.Unmarshal(read(graphPath), &jsonGraph) != nil ||
		!reflect.DeepEqual(htmlGraph, jsonGraph) || jsonGraph.PreviewProvider != "terraform" || jsonGraph.Validate() != nil {
		t.Fatal("HTML and JSON graphs disagree or are invalid")
	}

	output, err := run("query", "--input", graphPath, "--name", "run")
	var result graph.QueryResult
	if err != nil || json.Unmarshal(output, &result) != nil || result.Source != "terraform-preview" ||
		result.Total != 1 || result.ChangeCounts["update"] != 1 || len(result.Relations) == 0 {
		t.Fatalf("unexpected Terraform query: %v: %s", err, output)
	}

	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"preview", "--provider=terraform", "--no-open", "--output", htmlPath, "--costs"}, "do not support --costs"},
		{[]string{"render", "--provider=terraform", "--input", fixture, "--output", htmlPath, "--costs"}, "do not support --costs"},
		{[]string{"graph", "--provider=terraform", "--input", fixture, "--input", fixture, "--output", graphPath}, "expected a Terraform dependency graph"},
	} {
		if output, err := run(test.args...); err == nil || !bytes.Contains(output, []byte(test.want)) {
			t.Fatalf("%s: expected %q: %v: %s", test.args[0], test.want, err, output)
		}
	}
	if output, err := run("graph", "--provider=terraform", "--input", fixture, "--input", "../../testdata/terraform/shop.plan.dot", "--output", graphPath); err != nil {
		t.Fatalf("graph with Terraform dependencies: %v: %s", err, output)
	}
	if !bytes.Contains(read(graphPath), []byte(`"source": "terraform_plan_graph"`)) {
		t.Fatal("graph missed dependencies from the supplied plan graph")
	}
}
