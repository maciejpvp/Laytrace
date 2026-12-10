package pulumi

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

func TestReplacementPreview(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/pulumi/replacement-steps.preview.json")
	if err != nil {
		t.Fatal(err)
	}
	var preview struct{ Steps []step }
	if err := json.Unmarshal(raw, &preview); err != nil {
		t.Fatal(err)
	}
	g, err := Read(bytes.NewReader(raw))
	if err != nil || len(g.Nodes) != 2 {
		t.Fatalf("replacement preview: %+v, %v", g, err)
	}
	want := map[string]graph.ReplacementOrder{"createFirst": graph.CreateBeforeDelete, "deleteFirst": graph.DeleteBeforeCreate}
	for _, node := range g.Nodes {
		if order := want[node.Name]; order == "" || node.Change != graph.Replace || node.ReplacementOrder != order || !reflect.DeepEqual(node.ReplacementPaths, []string{"length"}) {
			t.Fatalf("unexpected replacement: %+v", node)
		}
	}
	for i, s := range preview.Steps {
		if s.Op != "replace" || !strings.HasSuffix(s.URN, "::deleteFirst") {
			continue
		}
		pair := replacementSteps(preview.Steps)[s.oldIdentity()]
		if pair.deleteOld == nil {
			t.Fatal("fixture is missing a delete step")
		}
		pair.deleteOld.RetainOnDelete = true
		if order := pair.order(i); order != "" {
			t.Fatalf("retained resource showed a delete: %q", order)
		}
		pair.deleteOld.RetainOnDelete = false
		pair.ambiguous = true
		if order := pair.order(i); order != "" {
			t.Fatalf("ambiguous steps showed an order: %q", order)
		}
	}
}

func TestPreviewUsesRefreshedState(t *testing.T) {
	file, err := os.Open("../../../testdata/pulumi/refresh-drift.preview.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	g, err := Read(file)
	if err != nil || len(g.Nodes) != 1 || g.Nodes[0].Change != graph.Update || g.Nodes[0].ReplacementOrder != "" {
		t.Fatalf("refreshed preview: %+v, %v", g, err)
	}
}

func TestLogicalReplacementPaths(t *testing.T) {
	const preview = `{"steps":[{"op":"replace","urn":"urn:pulumi:dev::example::pkg:index:Thing::thing",
		"oldState":{"urn":"urn:pulumi:dev::example::pkg:index:Thing::thing","type":"pkg:index:Thing",
			"inputs":{"credentials":"[secret]","folder\\backup":"[secret]","display\"name":{"wrapped":["\u005bsecret]"]}}},
		"newState":{"urn":"urn:pulumi:dev::example::pkg:index:Thing::thing","type":"pkg:index:Thing"},
		"replaceReasons":["settings"],
		"detailedDiff":{
			"settings[0].name":{"kind":"update-replace"},"credentials.privateKey":{"kind":"add-replace"},
			"[\"folder\\backup\"].privateKey":{"kind":"add-replace"},
			"[\"display\\\"name\"][\"privateKey\"]":{"kind":"add-replace"},
			"[\"unclosed.privateKey":{"kind":"add-replace"},
			"[\"public\\backup\"].name":{"kind":"add-replace"},"other":{"kind":"update"}}}]}`
	g, err := Read(strings.NewReader(preview))
	if err != nil || len(g.Nodes) != 1 {
		t.Fatalf("logical replacement: %+v, %v", g, err)
	}
	if node := g.Nodes[0]; node.ReplacementOrder != "" || !reflect.DeepEqual(node.ReplacementPaths, []string{`["public\backup"].name`, "settings[0].name"}) {
		t.Fatalf("unexpected replacement paths: %+v", node)
	}
}

func TestPreviewShowsPendingDeletionAlongsideCurrentResource(t *testing.T) {
	const preview = `{"steps":[
		{"op":"same","urn":"urn:pulumi:dev::example::pkg:index:Component::parent",
		 "oldState":{"urn":"urn:pulumi:dev::example::pkg:index:Component::parent","type":"pkg:index:Component"}},
		{"op":"same","urn":"urn:pulumi:dev::example::pkg:index:Component::dependency",
		 "oldState":{"urn":"urn:pulumi:dev::example::pkg:index:Component::dependency","type":"pkg:index:Component"}},
		{"op":"same","urn":"urn:pulumi:dev::example::pulumi:providers:aws::default",
		 "oldState":{"urn":"urn:pulumi:dev::example::pulumi:providers:aws::default","type":"pulumi:providers:aws",
		 "id":"current-provider","inputs":{"region":"eu-west-1"}}},
		{"op":"delete-replaced","urn":"urn:pulumi:dev::example::pulumi:providers:aws::default",
		 "oldState":{"urn":"urn:pulumi:dev::example::pulumi:providers:aws::default","type":"pulumi:providers:aws",
		 "id":"previous-provider","inputs":{"region":"eu-central-1"}}},
		{"op":"same","urn":"urn:pulumi:dev::example::aws:ebs/volume:Volume::volume",
		 "oldState":{"urn":"urn:pulumi:dev::example::aws:ebs/volume:Volume::volume","type":"aws:ebs/volume:Volume",
		 "id":"current","inputs":{"size":20},"provider":"urn:pulumi:dev::example::pulumi:providers:aws::default::current-provider"}},
		{"op":"delete-replaced","urn":"urn:pulumi:dev::example::aws:ebs/volume:Volume::volume",
		 "oldState":{"urn":"urn:pulumi:dev::example::aws:ebs/volume:Volume::volume","type":"aws:ebs/volume:Volume",
		 "id":"previous","inputs":{"size":100},"provider":"urn:pulumi:dev::example::pulumi:providers:aws::default::previous-provider",
		 "parent":"urn:pulumi:dev::example::pkg:index:Component::parent",
		 "dependencies":["urn:pulumi:dev::example::pkg:index:Component::dependency"]}}
	]}`
	var inventory cost.Inventory
	g, err := (Adapter{}).readSources(&inventory, Source{Reader: strings.NewReader(preview)})
	if err != nil {
		t.Fatal(err)
	}
	nodes := make(map[string]graph.Node)
	for _, node := range g.Nodes {
		nodes[node.Name] = node
	}
	current, previous := nodes["volume"], nodes["volume (previous instance)"]
	if current.Change != graph.Unchanged || previous.Change != graph.Delete || current.ID == previous.ID {
		t.Fatalf("expected separate current and previous nodes: %+v %+v", current, previous)
	}
	wantEdges := map[graph.Kind][2]string{
		graph.Contains:  {nodes["parent"].ID, previous.ID},
		graph.DependsOn: {previous.ID, nodes["dependency"].ID},
	}
	for _, edge := range g.Edges {
		if edge.State != "before" || wantEdges[edge.Kind] != [2]string{edge.From, edge.To} {
			t.Fatalf("unexpected edge: %+v", edge)
		}
		delete(wantEdges, edge.Kind)
	}
	if len(wantEdges) != 0 {
		t.Fatalf("missing previous-instance edges: %v", wantEdges)
	}
	type volumeCost struct {
		size   any
		region string
	}
	before := make(map[string]volumeCost)
	for _, res := range inventory.Before {
		before[res.ID] = volumeCost{res.Properties["size"], res.Region}
	}
	if !reflect.DeepEqual(before, map[string]volumeCost{
		current.ID: {float64(20), "eu-west-1"}, previous.ID: {float64(100), "eu-central-1"},
	}) {
		t.Fatalf("unexpected volumes in before inventory: %v", before)
	}
	if len(inventory.After) != 1 || inventory.After[0].ID != current.ID || inventory.After[0].Properties["size"] != float64(20) {
		t.Fatalf("unexpected volumes in after inventory: %+v", inventory.After)
	}
}
