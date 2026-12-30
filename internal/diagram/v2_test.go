package diagram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestCatalog(t *testing.T) {
	data, err := os.ReadFile("../../docs/examples/architecture-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Read(bytes.NewReader(data), nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := d.Graph()
	if err != nil || len(g.Edges) != 0 || g.Validate() != nil {
		t.Fatal("auxiliary graph", err)
	}
	for _, tc := range []struct{ old, new, want string }{
		{`"view:app"`, `"view:missing"`, "defaultView"},
		{`"parent": "workers"`, `"parent":"billing"`, "parent"},
		{`"operation": "jwt"`, `"operation":"jwt","message":{"from":"auth","to":"client","label":"call"}`, "operation"},
		{`"targetFunction": "checkout"`, `"targetFunction":"unknown"`, "targetFunction"},
		{`"outcome": "Invalid"`, `"outcome":"Valid"`, "outcome"},
		{`"to": "deny"`, `"to":"done"`, "vertices"},
		{`"sync": "all"`, `"sync":"maybe"`, "sync"},
		{`"id": "token"`, `"id":"token","change":"deleted"`, "comparison"},
		{`"id": "token"`, `"id":"bad id"`, "id"},
		{`"id": "token"`, `"id":"token","id":"other"`, "duplicate"},
		{`"id": "token"`, `"id":null`, "/id"},
		{`"id": "token"`, `"id":"token","extra":"hidden"`, "extra"},
	} {
		input := strings.Replace(string(data), tc.old, tc.new, 1)
		if _, err := Read(strings.NewReader(input), nil); err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s: %v", tc.new, err)
		}
	}
	c := d.V2
	for i := range 70 {
		id := fmt.Sprintf("extra%d", i)
		c.Nodes = append(c.Nodes, Component{Node: Node{Identity: Identity{ID: id, Name: id}}})
		c.Connections = append(c.Connections, Operation{Connection: Connection{ID: &id, Message: Message{From: "api", To: id, Label: "Call"}}})
		w := c.Workflows[0]
		w.ID = id
		c.Workflows = append(c.Workflows, w)
	}
	b, _ := json.Marshal(c)
	if _, err := Read(bytes.NewReader(b), nil); err != nil {
		t.Fatal(err)
	}
}

func TestWaitRetry(t *testing.T) {
	w := Process{Vertices: []Vertex{{ID: "a", Kind: "start"}, {ID: "b", Kind: "wait", Label: "Event"}, {ID: "c", Kind: "decision", Label: "Ready?"}, {ID: "d", Kind: "end"}}, Transitions: []Transition{{ID: "1", From: "a", To: "b"}, {ID: "2", From: "b", To: "c"}, {ID: "3", From: "c", To: "b", Outcome: "Retry", Retry: true}, {ID: "4", From: "c", To: "d", Outcome: "Done"}}}
	if err := w.validate(newReferences(), nil); err != nil {
		t.Fatal(err)
	}
	w.Transitions[2].Retry = false
	if err := w.validate(newReferences(), nil); err == nil {
		t.Fatal("accepted implicit cycle")
	}
}

func TestParallelIsolation(t *testing.T) {
	data, err := os.ReadFile("../../docs/examples/architecture-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var c Catalog
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	w := c.Workflows[1]
	// Both fork branches exist, but an exclusive merge cannot wait for them.
	for i, v := range w.Vertices {
		if v.Kind == "join" {
			w.Vertices[i].Kind = "merge"
			w.Vertices[i].Sync = ""
		}
	}
	if _, err := c.document(nil); err == nil || !strings.Contains(err.Error(), "join") {
		t.Fatalf("expected parallel control error, got %v", err)
	}
}

func TestHistoricalIsolation(t *testing.T) {
	data, err := os.ReadFile("../../testdata/diagram/cache.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		strings.Replace(string(data), `"operation":"read"`, `"operation":"always"`, 1),
		strings.Replace(string(data), `"get","read","put","authorize"`, `"get","always","put","authorize"`, 1),
	} {
		if _, err := Read(strings.NewReader(input), nil); err == nil {
			t.Fatal("historical call accepted on live path")
		}
	}
}

func TestCredentialFields(t *testing.T) {
	for _, input := range []string{`{"configuration":{"password":"dummyCanary"}}`, `{"sections":[{"text":"api_key=DummyCanary"}]}`, `{"source":"https://me:dummyCanary@host"}`, `{"code":"Authorization: Bearer dummyCanary"}`} {
		if err := Safe([]byte(input)); err == nil || strings.Contains(err.Error(), "Canary") {
			t.Fatal("unsafe credential or diagnostic")
		}
	}
	if err := Safe([]byte(`{"label":"JWT access token","response":{"token":"string"}}`)); err != nil {
		t.Fatal(err)
	}
}
