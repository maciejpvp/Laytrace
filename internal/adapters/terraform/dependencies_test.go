package terraform

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"laytrace/internal/graph"
)

func TestPlanGraphResolvesLocalThroughModuleInput(t *testing.T) {
	plan, err := os.Open("../../../testdata/terraform/shop.plan.json")
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	dot, err := os.Open("../../../testdata/terraform/shop.plan.dot")
	if err != nil {
		t.Fatal(err)
	}
	defer dot.Close()
	g, err := read(plan, dot)
	if err != nil {
		t.Fatal(err)
	}
	if g.OmittedRelations != 0 {
		t.Fatalf("omitted %d references", g.OmittedRelations)
	}
	handler := slices.IndexFunc(g.Nodes, func(n graph.Node) bool { return n.Name == "run" })
	queue := slices.IndexFunc(g.Nodes, func(n graph.Node) bool { return n.Name == `jobs["slow"]` })
	if handler < 0 || queue < 0 {
		t.Fatal("expected the handler and the selected queue")
	}
	for _, edge := range g.Edges {
		if edge.From == g.Nodes[handler].ID && edge.To == g.Nodes[queue].ID && edge.State == "after" {
			evidence := []graph.Evidence{{Source: "terraform_plan_graph", Resource: edge.From}}
			if edge.Kind == graph.DependsOn && reflect.DeepEqual(edge.Evidence, evidence) {
				return
			}
		}
	}
	t.Fatal("missing dependency through the local value and both module inputs")
}

func TestPreviewLocalKeepsStaticInstanceSelector(t *testing.T) {
	const dot = `digraph {
		"[root] local.selected (expand)" -> "[root] aws_lambda_function.worker (expand)"
	}`
	g := readRoutePlan(t, `{"resources":[
		{"address":"aws_sfn_state_machine.workflow","expressions":{"definition":{"references":["local.selected"]}}}
	]}`, []resource{
		plannedResource("aws_sfn_state_machine.workflow", nil),
		plannedResource("aws_lambda_function.worker[0]", nil),
		plannedResource("aws_lambda_function.worker[1]", nil),
	}, dot, previewSources{locals: map[string][]string{
		"local.selected": {"aws_lambda_function.worker[0].arn"},
	}})
	names := map[string]string{}
	for _, node := range g.Nodes {
		names[node.ID] = node.Name
	}
	for _, edge := range g.Edges {
		if names[edge.To] != "worker[0]" {
			t.Fatalf("local selected the wrong instance: %s", names[edge.To])
		}
	}
	if len(g.Edges) != 2 {
		t.Fatalf("expected a dependency and a flow to the same worker, got %v", g.Edges)
	}
}

func TestReadLocalDependencies(t *testing.T) {
	const dot = `digraph {
  "[root] module.db.local.alias (expand)" -> "[root] module.db.module.table.output.id (expand)"
  "[root] module.db.local.alias (expand)" -> "[root] module.db.aws_s3_bucket.bucket[\"key\"] (expand)"
  "[root] module.db.local.alias (expand)" -> "[root] module.db.local.constant (expand)"
  "[root] module.db.local.alias (expand)" -> "[root] module.db (expand)"
}`
	want := map[string][]string{
		"module.db.local.alias":    {"module.table.id", `aws_s3_bucket.bucket["key"]`, "local.constant"},
		"module.db.local.constant": nil,
	}
	got, err := readLocalDependencies(strings.NewReader(dot))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected local references: %v, %v", got, err)
	}
	for _, input := range []string{"CANARY_SECRET", "digraph G {\n}", "digraph {\n", `digraph {
  "[root] local.canary (expand)" -> "\iCANARY_SECRET"
}`} {
		_, err := readLocalDependencies(strings.NewReader(input))
		if err == nil || strings.Contains(err.Error(), "CANARY_SECRET") {
			t.Fatalf("unexpected graph error: %v", err)
		}
	}
}
