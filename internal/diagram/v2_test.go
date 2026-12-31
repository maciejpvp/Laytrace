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
		{`"operation": "tokenReturn"`, `"operation":"tokenReturn","message":{"from":"auth","to":"client","label":"call"}`, "operation"},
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
		strings.Replace(string(data), `"view:review"`, `"workflow:direct"`, 1),
		strings.Replace(string(data), `"operation":"read"`, `"operation":"always"`, 1),
		strings.Replace(string(data), `"get","read","put","authorize"`, `"get","always","put","authorize"`, 1),
	} {
		if _, err := Read(strings.NewReader(input), nil); err == nil {
			t.Fatal("historical call accepted on live path")
		}
	}
}

func TestCredentialFields(t *testing.T) {
	for _, input := range []string{
		`{"configuration":{"password":"dummyCanary"}}`,
		`{"configuration":{"DB_PASSWORD":"dummyCanary"}}`,
		`{"configuration":{"dbPassword":"dummyCanary"}}`,
		`{"configuration":{"githubToken":"dummyCanary"}}`,
		`{"configuration":{"Authorization":"Basic YTpi"}}`,
		`{"configuration":{"Authorization":"Bearer abc"}}`,
		`{"errors":{"INVALID_TOKEN":"Bearer dummyCanary"}}`,
		`{"errors":{"INVALID_TOKEN":"password=dummyCanary"}}`,
		`{"errors":{"access_token":"dummyCanary"}}`,
		`{"errors":{"DB_PASSWORD":"dummyCanary"}}`,
		`{"configuration":{"INVALID_TOKEN":"dummyCanary"}}`,
		`{"configuration":{"AWS_SECRET_ACCESS_KEY":"dummyCanary"}}`,
		`{"configuration":{"refreshToken":"dummyCanary"}}`,
		`{"configuration":{"Authorization":"Basic dummyCanary"}}`,
		`{"sections":[{"text":"api_key=DummyCanary"}]}`,
		`{"source":"https://me:dummyCanary@host"}`,
		`{"code":"Authorization: Bearer dummyCanary"}`,
		`{"authentication":"Bearer authentication required. Bearer dummyCanary"}`,
		`{"authentication":"Bearer authentication.dummyCanary"}`,
		`{"code":"Authorization: Basic dummyCanary"}`,
		`{"code":"{\"password\":\"dummyCanary\"}"}`,
		`{"description":"-----BEGIN PKCS8 PRIVATE KEY----- dummyCanary"}`,
	} {
		if err := Safe([]byte(input)); err == nil || strings.Contains(err.Error(), "Canary") {
			t.Errorf("unsafe credential or diagnostic for %s", input)
		}
	}
	if err := Safe([]byte(`{"label":"JWT access token","authentication":"Bearer authentication","response":{"token":"string","refreshToken":"JWT","password":"String"}}`)); err != nil {
		t.Fatal(err)
	}
}

func TestNestedExitBeforeRequiredJoin(t *testing.T) {
	w := Process{
		Vertices: []Vertex{
			{ID: "start", Kind: "start"}, {ID: "outer", Kind: "fork", Sync: "all"},
			{ID: "pay", Kind: "decision", Label: "Paid?"}, {ID: "reserve", Kind: "action", Label: "Reserve"},
			{ID: "join", Kind: "join", Sync: "all"}, {ID: "done", Kind: "end"},
			{ID: "abort", Kind: "fork", Sync: "independent"}, {ID: "refund", Kind: "end"}, {ID: "notify", Kind: "end"},
		},
		Transitions: []Transition{
			{ID: "1", From: "start", To: "outer"}, {ID: "2", From: "outer", To: "pay"},
			{ID: "3", From: "outer", To: "reserve"}, {ID: "4", From: "reserve", To: "join"},
			{ID: "5", From: "pay", To: "join", Outcome: "Yes"}, {ID: "6", From: "pay", To: "abort", Outcome: "No"},
			{ID: "7", From: "abort", To: "refund"}, {ID: "8", From: "abort", To: "notify"},
			{ID: "9", From: "join", To: "done"},
		},
	}
	if err := w.validate(newReferences(), nil); err == nil || !strings.Contains(err.Error(), "exits before join") {
		t.Fatalf("nested fork bypassed required join: %v", err)
	}
	w.Vertices[1].Sync, w.Vertices[4].Sync = "any", "any"
	if err := w.validate(newReferences(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestIndependentBranches(t *testing.T) {
	w := Process{
		Vertices: []Vertex{
			{ID: "start", Kind: "start"}, {ID: "split", Kind: "fork", Sync: "independent"},
			{ID: "a", Kind: "action", Label: "Record"}, {ID: "b", Kind: "action", Label: "Notify"},
			{ID: "done", Kind: "end"}, {ID: "sent", Kind: "end"},
		},
		Transitions: []Transition{
			{ID: "1", From: "start", To: "split"}, {ID: "2", From: "split", To: "a"},
			{ID: "3", From: "split", To: "b"}, {ID: "4", From: "a", To: "done"},
			{ID: "5", From: "b", To: "sent"},
		},
	}
	if err := w.validate(newReferences(), nil); err != nil {
		t.Fatal(err)
	}
	w.Vertices = w.Vertices[:5]
	w.Transitions[4].To = "a"
	for _, retry := range []bool{false, true} {
		w.Transitions[4].Retry = retry
		w.Transitions[4].Outcome = "Recorded"
		if err := w.validate(newReferences(), nil); err == nil {
			t.Errorf("independent branch can enter its sibling (retry=%v)", retry)
		}
	}
}

func TestRetryAfterJoin(t *testing.T) {
	w := Process{
		Vertices: []Vertex{
			{ID: "start", Kind: "start"}, {ID: "pending", Kind: "decision", Label: "More jobs?"},
			{ID: "split", Kind: "fork", Sync: "all"}, {ID: "done", Kind: "end"},
			{ID: "a", Kind: "action", Label: "Record"}, {ID: "b", Kind: "action", Label: "Notify"},
			{ID: "both", Kind: "join", Sync: "all"},
		},
		Transitions: []Transition{
			{ID: "1", From: "start", To: "pending"}, {ID: "2", From: "pending", To: "split", Outcome: "Yes"},
			{ID: "3", From: "pending", To: "done", Outcome: "No"}, {ID: "4", From: "split", To: "a"},
			{ID: "5", From: "split", To: "b"}, {ID: "6", From: "a", To: "both"},
			{ID: "7", From: "b", To: "both"}, {ID: "8", From: "both", To: "pending", Retry: true, Outcome: "Next job"},
		},
	}
	if err := w.validate(newReferences(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestCurrentReferencesToRemovedFunctions(t *testing.T) {
	const definition = `{"schemaVersion":2,"title":"Test","defaultView":"view:app",
		"comparison":{"base":"before","target":"after","scope":"Test"},
		"nodes":[{"id":"a","name":"API",%s}],
		"connections":[],"workflows":[],"views":[{"id":"app","kind":"application","name":"App","nodes":["a"],"connections":[]}]}`
	const removed = `"functions":[{"id":"old","name":"Old","change":"deleted"}]`
	for _, fields := range []string{
		removed + `,"endpoints":[{"endpoint":"/","targetFunction":"old"}]`,
		`"internals":{"nodes":[{"id":"b","name":"Handler",` + removed + `}],
		  "connections":[{"from":"b","to":"b","label":"Call","details":{"targetFunction":"old"}}]}`,
	} {
		input := fmt.Sprintf(definition, fields)
		if _, err := Read(strings.NewReader(input), nil); err == nil || !strings.Contains(err.Error(), "historical") {
			t.Errorf("expected historical target error, got %v", err)
		}
	}
}
