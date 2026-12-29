package diagram

import (
	"strings"
	"testing"
)

const minimal = `{"schemaVersion":1,"title":"Test","nodes":[{"id":"a","name":"A"}],"connections":[]}`
const message = `{"from":"a","to":"a","label":"Call"}`

func TestStrictDocument(t *testing.T) {
	flow := strings.TrimSuffix(minimal, "}") + `,"workflows":[{"id":"f","name":"Flow","steps":[` + message + `]}]}`
	for _, tc := range []struct{ input, want string }{
		{minimal + minimal, "after"},
		{strings.Repeat(" ", MaxBytes+1), "1 MiB"},
		{strings.Replace(minimal, "1", "2", 1), "schemaVersion"},
		{strings.Replace(minimal, "Test", " ", 1), "title"},
		{strings.Replace(minimal, "title", "Title", 1), "Title"},
		{strings.Replace(minimal, `"title"`, `"title":"t","title"`, 1), "duplicate"},
		{strings.Replace(minimal, `"a"`, `"bad id"`, 1), "nodes[0].id"},
		{strings.Replace(minimal, `"A"}`, `"A"},{"id":"a","name":"B"}`, 1), "nodes[1].id"},
		{strings.Replace(minimal, `"A"}`, `"A","icon":"https://example.com"}`, 1), "nodes[0].icon"},
		{strings.Replace(minimal, `"A"}`, `"A","icon":null}`, 1), "/nodes/0/icon"},
		{strings.Replace(minimal, "[]", `[{"from":"a","to":"x","label":"missing"}]`, 1), "connections[0].to"},
		{strings.Replace(flow, `"from":"a"`, `"from":"x"`, 1), "steps[0].from"},
		{strings.Replace(flow, `"label"`, `"extra"`, 1), "/workflows/0/steps/0"},
		{strings.Replace(flow, message, `{"decision":"?","yes":[],"no":[]}`, 1), "steps[0].yes"},
		{strings.Replace(flow, message, `{"decision":"?","yes":[`+message+`]}`, 1), "steps[0].no"},
		{strings.Replace(flow, message, `{"decision":"?","yes":[{"decision":"?"}],"no":[]}`, 1), "/yes/0"},
		{strings.Replace(flow, message, `{"decision":"?","label":"","yes":[],"no":[]}`, 1), "either"},
		{strings.Replace(flow, `"steps":[`, `"steps":[`+message+`]},{"id":"f","name":"Other","steps":[`, 1), "workflows[1].id"},
	} {
		if _, err := Read(strings.NewReader(tc.input), nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}

func TestGraphKeepsInteractionsAndValidates(t *testing.T) {
	input := strings.Replace(minimal, "[]", "["+message+","+message+`,{"from":"a","to":"a","label":"Again","description":"repeat"}]`, 1)
	doc, err := Read(strings.NewReader(input), nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := doc.Graph()
	if err != nil || len(g.Edges) != 1 || len(g.Edges[0].Evidence) != 2 || g.Edges[0].Evidence[0].Details != "repeat" || len(doc.Connections) != 3 {
		t.Fatalf("bad graph: %+v %v", g, err)
	}
	doc.Connections[0].To = "missing"
	if _, err := doc.Graph(); err == nil {
		t.Fatal("dangling graph accepted")
	}
}
