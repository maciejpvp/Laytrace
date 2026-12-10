package terraform

import (
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/graph"
)

func read(reader, dependencies io.Reader) (graph.Graph, error) {
	return (Adapter{}).readPlan(reader, dependencies, previewSources{}, nil)
}

func TestPlanGraph(t *testing.T) {
	file, err := os.Open("../../../testdata/terraform/shop.plan.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	g, err := read(file, nil)
	if err != nil {
		t.Fatal(err)
	}
	const (
		root    = "Terraform root."
		handler = "module.checkout.module.handler.run"
		fast    = root + `jobs["fast.v1]\""]`
		slow    = root + `jobs["slow"]`
		east    = `module.workers["east"].incoming`
		west    = `module.workers["west"].incoming`
	)
	wantChanges := map[string]graph.Change{
		handler: graph.Update, fast: graph.Create, slow: graph.Replace, east: graph.Replace, west: graph.Unchanged,
		root + "shop": graph.Create, root + "orders": graph.Unchanged, root + "legacy": graph.Delete, root + "data.current": graph.Unchanged,
	}
	nodeNames := map[string]string{}
	gotChanges := map[string]graph.Change{}
	for _, node := range g.Nodes {
		name := node.Stack + "." + node.Name
		nodeNames[node.ID] = name
		gotChanges[name] = node.Change
		switch name {
		case slow:
			if node.ReplacementOrder != graph.CreateBeforeDelete || !reflect.DeepEqual(node.ReplacementPaths, []string{"settings[0].name", `tags["team.name"]`}) {
				t.Fatalf("unexpected create-first replacement: %+v", node)
			}
		case east:
			if node.ReplacementOrder != graph.DeleteBeforeCreate || node.ReplacementReason != graph.ReplacementRequested || len(node.ReplacementPaths) != 0 {
				t.Fatalf("unexpected delete-first replacement: %+v", node)
			}
		}
	}
	if !reflect.DeepEqual(gotChanges, wantChanges) {
		t.Fatalf("unexpected resources: %v", gotChanges)
	}
	type edge struct{ from, to, state string }
	wantEdges := map[edge][]string{
		{handler, root + "orders", "before"}:      {"terraform_state_dependency"},
		{handler, root + "legacy", "before"}:      {"terraform_state_dependency"},
		{handler, root + "orders", "after"}:       {"terraform_reference"},
		{handler, root + "data.current", "after"}: {"terraform_depends_on"},
		{handler, fast, "after"}:                  {"terraform_reference"},
		{handler, east, "after"}:                  {"terraform_reference"},
		{root + "shop", handler, "after"}:         {"terraform_depends_on", "terraform_reference"},
		{root + "shop", fast, "after"}:            {"terraform_reference"},
		{root + "shop", slow, "after"}:            {"terraform_reference"},
	}
	gotEdges := map[edge][]string{}
	for _, relation := range g.Edges {
		if relation.Kind != graph.DependsOn {
			continue
		}
		key := edge{nodeNames[relation.From], nodeNames[relation.To], relation.State}
		for _, evidence := range relation.Evidence {
			if evidence.Resource != relation.From {
				t.Fatalf("unexpected evidence resource: %+v", evidence)
			}
			gotEdges[key] = append(gotEdges[key], evidence.Source)
		}
	}
	if !reflect.DeepEqual(gotEdges, wantEdges) || g.OmittedRelations != 1 {
		t.Fatalf("unexpected dependencies: %v (omitted %d)", gotEdges, g.OmittedRelations)
	}
}

func TestReplacementTriggeredByAnotherResource(t *testing.T) {
	const plan = `{
		"format_version":"1.2",
		"planned_values":{},
		"configuration":{"root_module":{}},
		"resource_changes":[{
			"address":"terraform_data.service",
			"mode":"managed",
			"type":"terraform_data",
			"name":"service",
			"action_reason":"replace_by_triggers",
			"change":{"actions":["delete","create"]}
		}]
	}`
	g, err := read(strings.NewReader(plan), nil)
	if err != nil || len(g.Nodes) != 1 || g.Nodes[0].ReplacementReason != graph.ReplacementTriggered {
		t.Fatalf("expected a lifecycle-triggered replacement: %+v, %v", g, err)
	}
}

func TestPlanInput(t *testing.T) {
	const empty = `{"format_version":"1.20","planned_values":{},"configuration":{"root_module":{}}}`
	g, err := read(strings.NewReader(empty), nil)
	if err != nil || len(g.Nodes) != 0 || len(g.Edges) != 0 {
		t.Fatalf("empty plan: %+v, %v", g, err)
	}

	const start = `{"format_version":"1.2","planned_values":{},"configuration":{"root_module":{}},"resource_changes":[`
	const resource = `{"address":"aws_s3_bucket.example","mode":"managed","type":"aws_s3_bucket","name":"example","change":{"actions":["update"]}}`
	for _, test := range []struct{ name, input, diagnostic string }{
		{"malformed", `{"configuration":CANARY_TERRAFORM_SECRET}`, "expected one Terraform JSON plan"},
		{"state", `{"format_version":"1.0","values":{"root_module":{}}}`, "expected one Terraform JSON plan"},
		{"trailing", empty + `{"value":"CANARY_TERRAFORM_SECRET"}`, "expected one Terraform JSON plan"},
		{"version", strings.Replace(empty, "1.20", "2.0", 1), "expected 1.x"},
		{"errored", `{"errored":true}`, "errored Terraform plan"},
		{"unknown action", start + strings.Replace(resource, "update", "CANARY_TERRAFORM_SECRET", 1) + `]}`, "unsupported Terraform resource action"},
		{"invalid action list", start + strings.Replace(resource, "update", "create,delete", 1) + `]}`, "unsupported Terraform resource action"},
		{"duplicate change", start + resource + "," + resource + `]}`, "invalid or duplicate Terraform resource change"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := read(strings.NewReader(test.input), nil)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) || strings.Contains(err.Error(), "CANARY_TERRAFORM_SECRET") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestRetainTerraformResources(t *testing.T) {
	const resource = `{"format_version":"1.2","planned_values":{},"configuration":{"root_module":{}},"resource_changes":[
		{"address":"aws_s3_bucket.bucket","mode":"managed","type":"aws_s3_bucket","name":"bucket",
		 "change":{"actions":ACTIONS,"before":{"tags_all":{"Backup":"daily"}}}}
	]}`
	for _, tt := range []struct {
		actions string
		change  graph.Change
		order   graph.ReplacementOrder
	}{
		{`["forget"]`, graph.Delete, ""},
		{`["forget","create"]`, graph.Replace, graph.ForgetBeforeCreate},
		{`["create","forget"]`, graph.Replace, graph.CreateBeforeForget},
	} {
		t.Run(tt.actions, func(t *testing.T) {
			g, err := read(strings.NewReader(strings.Replace(resource, "ACTIONS", tt.actions, 1)), nil)
			if err != nil || len(g.Nodes) != 1 {
				t.Fatalf("want one valid resource: %+v, %v", g, err)
			}
			node := g.Nodes[0]
			if node.Change != tt.change || node.Retained != (tt.change == graph.Delete) || node.ReplacementOrder != tt.order {
				t.Fatalf("incorrect retention metadata: %+v", node)
			}
		})
	}
}

func TestPriorDependenciesStayInTheirModuleInstance(t *testing.T) {
	const declaration = "module.pair.terraform_data.input"
	before := map[string]resource{
		`module.pair["east"].terraform_data.consumer`: {DependsOn: []string{declaration}},
		`module.pair["west"].terraform_data.consumer`: {DependsOn: []string{declaration}},
		`module.pair["east"].terraform_data.input`:    {},
		`module.pair["west"].terraform_data.input`:    {},
	}
	ids := map[string]string{}
	for address := range before {
		ids[address] = address
	}
	var g graph.Graph
	links := planLinks{graph: &g, edges: make(adapter.EdgeIndex)}
	addPriorDependencies(before, ids, &links)
	if len(g.Edges) != 2 || g.OmittedRelations != 0 {
		t.Fatalf("unexpected before dependencies: %v", g.Edges)
	}
	for _, edge := range g.Edges {
		if edge.To != strings.TrimSuffix(edge.From, "consumer")+"input" {
			t.Fatalf("dependency crossed module instances: %v", edge)
		}
	}
}
