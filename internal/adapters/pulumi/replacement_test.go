package pulumi

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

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
		{"op":"same","urn":"urn:pulumi:dev::example::pkg:index:Thing::thing",
		 "oldState":{"urn":"urn:pulumi:dev::example::pkg:index:Thing::thing","type":"pkg:index:Thing","id":"current"}},
		{"op":"delete-replaced","urn":"urn:pulumi:dev::example::pkg:index:Thing::thing",
		 "oldState":{"urn":"urn:pulumi:dev::example::pkg:index:Thing::thing","type":"pkg:index:Thing","id":"previous"}}
	]}`
	g, err := Read(strings.NewReader(preview))
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]graph.Change)
	for _, node := range g.Nodes {
		got[node.Name] = node.Change
	}
	want := map[string]graph.Change{"thing": graph.Unchanged, "thing (previous instance)": graph.Delete}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %v, want %v", got, want)
	}
}
