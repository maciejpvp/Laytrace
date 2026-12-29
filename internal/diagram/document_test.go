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

func TestTechnicalReferences(t *testing.T) {
	const input = `{"schemaVersion":1,"title":"Test","nodes":[
		{"id":"a","name":"A","functions":[{"id":"f","name":"F","input":{"x":"string"}}]},
		{"id":"b","name":"B"}],
		"connections":[{"id":"c","from":"b","to":"a","label":"Call","details":{"targetFunction":"f","mode":"async"}}],
		"workflows":[{"id":"w","name":"Flow","steps":[{"operation":"c"},
			{"decision":"Again?","yes":[{"operation":"c"}],"no":[{"from":"a","to":"b","label":"Done"}]}]}]}`
	if _, err := Read(strings.NewReader(input), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ old, replace, want string }{
		{`"input"`, `"extra"`, "extra"},
		{`"x":"string"`, `"x":42`, "functions[0].input"},
		{`"x":"string"`, `"x":{"type":"int"}`, "functions[0].input"},
		{`"x":"string"`, `"x":"` + strings.Repeat("x", 501) + `"`, "functions[0].input"},
		{`"name":"F"`, `"name":"F"},{"id":"f","name":"G"`, "functions[1].id"},
		{`"name":"A"`, `"name":"A","endpoints":[{"endpoint":"/","targetFunction":"g"}]`, "endpoints[0].targetFunction"},
		{`"name":"A"`, `"name":"A","sections":[{"title":"Info","text":" "}]`, "sections[0]"},
		{`"name":"A"`, `"name":"A","code":"` + strings.Repeat("x", 4001) + `"`, "nodes[0].code"},
		{`"name":"A"`, `"name":"A","internals":{"nodes":[{"id":"x","name":"X"}],"connections":[` + message + `]}`, "internals.connections[0].from"},
		{`"to":"a"`, `"to":"b"`, "details.targetFunction"},
		{`"async"`, `"unknown"`, "details.mode"},
		{`"mode":"async"`, `"request":{}`, "details.request"},
		{`"mode":"async"`, `"url":"x"`, "url"},
		{`"id":"c"`, `"id":""`, "connections[0].id"},
		{`"id":"c"`, `"id":"c","from":"a","to":"a","label":"first"},{"id":"c"`, "connections[1].id"},
		{`"operation":"c"`, `"operation":"c","label":"override"`, "steps[0].operation"},
		{`"operation":"c"`, `"operation":"c","condition":" "`, "steps[0].condition"},
		{`"yes":[{"operation":"c"`, `"yes":[{"operation":"z"`, "yes[0].operation"},
	} {
		got := strings.Replace(input, tc.old, tc.replace, 1)
		if _, err := Read(strings.NewReader(got), nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: want %q, got %v", tc.old, tc.want, err)
		}
	}
}

func TestInternalsDepth(t *testing.T) {
	input := minimal
	for range 4 {
		child := strings.TrimPrefix(input, `{"schemaVersion":1,"title":"Test",`)
		input = strings.Replace(minimal, `"name":"A"}`, `"name":"A","internals":{`+child+`}`, 1)
	}
	if _, err := Read(strings.NewReader(input), nil); err != nil {
		t.Fatal(err)
	}
	input = strings.Replace(input, `"name":"A"}`, `"name":"A","internals":{"nodes":[],"connections":[]}}`, 1)
	if _, err := Read(strings.NewReader(input), nil); err == nil || !strings.Contains(err.Error(), "4 levels") {
		t.Fatal(err)
	}
}

func TestAuthoredChanges(t *testing.T) {
	for status, want := range map[string]string{"created": "create", "modified": "update", "unchanged": "unchanged", "not-modified": "unchanged", "deleted": "delete"} {
		input := strings.Replace(minimal, `"name":"A"`, `"name":"A","change":"`+status+`"`, 1)
		doc, err := Read(strings.NewReader(input), nil)
		if err != nil {
			t.Fatal(err)
		}
		g, err := doc.Graph()
		if err != nil || string(g.Nodes[0].Change) != want {
			t.Fatalf("%s: %v, %v", status, g, err)
		}
	}
	for _, input := range []string{
		strings.Replace(minimal, `"name":"A"`, `"name":"A","change":""`, 1),
		strings.Replace(minimal, "[]", `[{"from":"a","to":"a","label":"Bad","change":"other"}]`, 1),
		strings.Replace(minimal, `"name":"A"`, `"name":"A","endpoints":[{"endpoint":"/","change":"other"}]`, 1),
	} {
		if _, err := Read(strings.NewReader(input), nil); err == nil || !strings.Contains(err.Error(), ".change") {
			t.Errorf("expected change error, got %v", err)
		}
	}
}
