package graph

import "testing"

func TestChangeRulesRequireAnArray(t *testing.T) {
	g := Graph{SchemaVersion: 1, ChangeRules: &ChangeRuleReport{}}
	if g.Validate() == nil {
		t.Fatal("accepted a change rules report without a rules array")
	}
	g.ChangeRules.Rules = []ChangeRule{}
	if err := g.Validate(); err != nil {
		t.Fatalf("rejected an empty rules array: %v", err)
	}
}

func TestValidateTopology(t *testing.T) {
	base := func(kind Kind) Graph {
		return Graph{SchemaVersion: 1, Nodes: []Node{{ID: "a", Name: "a", Type: "test"}, {ID: "b", Name: "b", Type: "test"}}, Edges: []Edge{{From: "a", To: "b", Kind: kind, Evidence: []Evidence{{Source: "test"}}}, {From: "b", To: "a", Kind: kind, Evidence: []Evidence{{Source: "test"}}}}}
	}
	if err := base(DependsOn).Validate(); err != nil {
		t.Fatal("dependency cycles should be allowed", err)
	}
	if err := base(Contains).Validate(); err == nil {
		t.Fatal("accepted cyclic hierarchy")
	}
	g := base(DependsOn)
	g.Edges[0].To = "missing"
	if g.Validate() == nil {
		t.Fatal("accepted dangling edge")
	}
	g = base(DependsOn)
	g.Nodes[0].Change = "unknown"
	if g.Validate() == nil {
		t.Fatal("accepted unknown change")
	}
	g = base(Contains)
	g.Edges[0].State = "before"
	g.Edges[1].State = "after"
	if err := g.Validate(); err != nil {
		t.Fatal("combined before/after topology incorrectly treated as cycle", err)
	}
}

func TestDescriptionNormalization(t *testing.T) {
	g := Graph{Edges: []Edge{{Evidence: []Evidence{{Source: "aws_rule", Label: "POST /x", Details: "b"}, {Source: "aws_rule", Label: "GET /x", Details: "b"}, {Source: "aws_rule", Label: "GET /x", Details: "a"}}}}}
	g.Normalize()
	if g.Edges[0].Evidence[0].Label != "GET /x" || g.Edges[0].Evidence[0].Details != "a" || g.Edges[0].Evidence[2].Label != "POST /x" {
		t.Fatal("unstable description order")
	}
}

func TestValidateContainmentWithSharedAncestors(t *testing.T) {
	g := Graph{SchemaVersion: 1}
	for _, id := range []string{"root", "branch", "left", "right"} {
		g.Nodes = append(g.Nodes, Node{ID: id, Name: id, Type: "test"})
	}
	contains := func(from, to string) Edge {
		return Edge{From: from, To: to, Kind: Contains, Evidence: []Evidence{{Source: "test"}}}
	}
	g.Edges = []Edge{contains("root", "branch"), contains("branch", "left"), contains("branch", "right")}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	g.Edges = append(g.Edges, contains("left", "root"))
	if err := g.Validate(); err == nil || err.Error() != "cyclic resource parents" {
		t.Fatalf("expected containment cycle, got %v", err)
	}
}
