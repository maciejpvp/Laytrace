package pulumi

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"laytrace/internal/changerules"
	"laytrace/internal/graph"
)

func TestPreviewChangeRules(t *testing.T) {
	const resourceType = "aws:s3/bucketV2:BucketV2"
	const urn = "urn:pulumi:dev::backup::" + resourceType + "::Bucket"
	rules, err := changerules.Read(strings.NewReader(`[
		{"id":"backup","message":"Backup changed","resourceType":"aws:s3/bucketV2:BucketV2","path":["tags","Backup"],"changed":true,"showValues":true}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	state := func(id, tags string) *resource {
		return &resource{URN: urn, Type: resourceType, ID: id, Inputs: map[string]json.RawMessage{"tags": json.RawMessage(tags)}}
	}
	daily := state("old", `{"Backup":"daily"}`)
	retained := *daily
	retained.RetainOnDelete = true
	full := state("new", `{"Backup":"full","Unrelated":"[secret]"}`)
	secretOutput := *full
	secretOutput.AdditionalSecretOutputs = []string{"tags"}
	a := Adapter{changeRules: rules}
	for _, tt := range []struct {
		name, op  string
		old, next *resource
		want      graph.ChangeRuleValues
		blocked   bool
	}{
		{name: "create", op: "create", next: full, want: graph.ChangeRuleValues{After: `"full"`}},
		{name: "update", op: "update", old: daily, next: full, want: graph.ChangeRuleValues{Before: `"daily"`, After: `"full"`}},
		{name: "delete", op: "delete", old: daily, want: graph.ChangeRuleValues{Before: `"daily"`}},
		{name: "retained resource", op: "delete", old: &retained},
		{name: "replace", op: "replace", old: daily, next: full, want: graph.ChangeRuleValues{Before: `"daily"`, After: `"full"`}},
		{name: "masked parent", op: "update", old: daily, next: state("new", `"[secret]"`), blocked: true},
		{name: "unknown tag", op: "update", old: daily, next: state("new", `{"Backup":"`+unknownValue+`"}`), blocked: true},
		{name: "wrapped secret", op: "update", old: state("old", `{"Backup":{"4dabf18193072939515e22adb298388d":"1b47061264138c4ac30d75fd1eb44270","value":"synthetic-canary"}}`), next: full, blocked: true},
		{name: "input echoed by a declared secret output", op: "update", old: daily, next: &secretOutput, blocked: true},
		{name: "missing snapshot", op: "update", old: daily, next: &resource{URN: urn, Type: resourceType}, blocked: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			steps := []step{{Op: tt.op, URN: urn, Old: tt.old, New: tt.next}}
			if tt.op == "replace" {
				steps = append([]step{{Op: "create-replacement", URN: urn, Old: tt.old, New: tt.next}}, steps...)
				steps = append(steps, step{Op: "delete-replaced", URN: urn, Old: tt.old})
			}
			data, err := json.Marshal(struct {
				Steps []step `json:"steps"`
			}{steps})
			if err != nil {
				t.Fatal(err)
			}
			g, err := a.readSources(nil, Source{Reader: bytes.NewReader(data)})
			if err != nil || len(g.Nodes) != 1 {
				t.Fatalf("want one valid node: %+v, %v", g, err)
			}
			node := g.Nodes[0]
			if tt.blocked {
				if len(node.ChangeRuleMatches) != 0 || len(node.ChangeRuleValues) != 0 ||
					!slices.Equal(node.ChangeRuleUnavailable, []string{"backup"}) || g.ChangeRules.Rules[0].Unavailable != 1 {
					t.Fatalf("unavailable input produced a rule result: %+v, before mask %s, after mask %s", node,
						changeRuleSnapshot(tt.old).Unknown, changeRuleSnapshot(tt.next).Unknown)
				}
			} else {
				var matches []string
				if tt.want != (graph.ChangeRuleValues{}) {
					matches = []string{"backup"}
				}
				if !slices.Equal(node.ChangeRuleMatches, matches) || node.ChangeRuleValues["backup"] != tt.want ||
					len(node.ChangeRuleUnavailable) != 0 {
					t.Fatalf("incorrect rule result: %+v", node)
				}
			}
		})
	}
}
