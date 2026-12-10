package pulumi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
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
			if node.Retained != (tt.name == "retained resource") {
				t.Fatalf("incorrect retention status: %+v", node)
			}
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

func TestPreviewEffectiveAWSChangeRules(t *testing.T) {
	const resourceType = "aws:s3/bucketV2:BucketV2"
	const urn = "urn:pulumi:dev::backup::" + resourceType + "::Bucket"
	rules, err := changerules.Read(strings.NewReader(`[
		{"id":"backup","message":"Full backup enabled","resourceType":"aws:s3/bucketV2:BucketV2","path":["tagsAll","Backup"],"becomes":"full","showValues":true}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	state := func(direct, effective string) *resource {
		res := &resource{URN: urn, Type: resourceType, Inputs: map[string]json.RawMessage{"tags": json.RawMessage(direct)}}
		if effective != "" {
			res.Outputs = map[string]json.RawMessage{"tagsAll": json.RawMessage(effective)}
		}
		return res
	}
	maskedLegacyInput := state(`{}`, `{"Backup":"full"}`)
	maskedLegacyInput.Inputs["tagsAll"] = json.RawMessage(`{"Backup":"[secret]"}`)
	for _, tt := range []struct {
		name        string
		next        *resource
		unavailable bool
	}{
		{name: "inherited tag changed", next: state(`{}`, `{"Backup":"full"}`)},
		{name: "output missing", next: state(`{}`, ""), unavailable: true},
		{name: "output null", next: state(`{}`, `null`), unavailable: true},
		{name: "output unknown", next: state(`{}`, `"`+unknownValue+`"`), unavailable: true},
		{name: "effective map echoes masked input", next: state(`{"Backup":"[secret]"}`, `{"Backup":"full"}`), unavailable: true},
		{name: "effective map echoes masked legacy input", next: maskedLegacyInput, unavailable: true},
		{name: "unrelated masked tag", next: state(`{"Confidential":"[secret]"}`, `{"Backup":"full","Confidential":"[secret]"}`)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			steps, err := json.Marshal([]step{{Op: "update", URN: urn, Old: state(`{}`, `{"Backup":"daily"}`), New: tt.next}})
			if err != nil {
				t.Fatal(err)
			}
			b := graphBuilder{changeRules: rules, nodeIDs: map[string]string{}}
			b.graph.ChangeRules = rules.Report()
			var root string
			if err := b.readPreview(steps, "", &root, nil); err != nil || len(b.graph.Nodes) != 1 {
				t.Fatalf("want one valid node: %+v, %v", b.graph, err)
			}
			node := b.graph.Nodes[0]
			if tt.unavailable {
				if len(node.ChangeRuleMatches) != 0 || len(node.ChangeRuleValues) != 0 ||
					!slices.Equal(node.ChangeRuleUnavailable, []string{"backup"}) {
					t.Fatalf("unavailable effective tag produced a rule result: %+v", node)
				}
				return
			}
			if node.ChangeRuleValues["backup"] != (graph.ChangeRuleValues{Before: `"daily"`, After: `"full"`}) {
				t.Fatalf("incorrect effective tag result: %+v", node)
			}
		})
	}
}

func TestPreviewAWSProviderDefaultTagsRule(t *testing.T) {
	rules, err := changerules.Read(strings.NewReader(`[
		{"id":"backup","message":"AWS provider enabled full backup","resourceType":"pulumi:providers:aws","path":["defaultTags","tags","Backup"],"becomes":"full"}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	const providerURN = "urn:pulumi:dev::backup::pulumi:providers:aws::default_7_48_0"
	state := func(config string) *resource {
		return &resource{URN: providerURN, Type: awsProviderType,
			Inputs: map[string]json.RawMessage{"defaultTags": json.RawMessage(config)}}
	}
	for _, tt := range []struct {
		name        string
		rules       *changerules.Rules
		next        *resource
		match       bool
		unavailable bool
	}{
		{name: "default changes", rules: rules, next: state(`"{\"tags\":{\"Backup\":\"full\"}}"`), match: true},
		{name: "masked config", rules: rules, next: state(`"[secret]"`), unavailable: true},
		{name: "provider stays hidden without targeted rules", next: state(`"{\"tags\":{\"Backup\":\"full\"}}"`)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			steps, err := json.Marshal([]step{{Op: "update", URN: providerURN, Old: state(`"{\"tags\":{\"Backup\":\"daily\"}}"`), New: tt.next}})
			if err != nil {
				t.Fatal(err)
			}
			b := graphBuilder{changeRules: tt.rules, nodeIDs: map[string]string{}}
			b.graph.ChangeRules = tt.rules.Report()
			var root string
			if err := b.readPreview(steps, "", &root, nil); err != nil {
				t.Fatal(err)
			}
			if tt.rules == nil {
				if len(b.graph.Nodes) != 0 {
					t.Fatalf("provider unexpectedly appeared: %+v", b.graph.Nodes)
				}
				return
			}
			if len(b.graph.Nodes) != 1 {
				t.Fatalf("want one provider: %+v", b.graph.Nodes)
			}
			node := b.graph.Nodes[0]
			if slices.Contains(node.ChangeRuleMatches, "backup") != tt.match ||
				slices.Contains(node.ChangeRuleUnavailable, "backup") != tt.unavailable {
				t.Fatalf("incorrect provider rule result: %+v", node)
			}
		})
	}
}

func TestPreviewReadsEffectiveAWSTagEvents(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Pulumi uses a shell script")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	const urn = "urn:pulumi:dev::backup::aws:s3/bucketV2:BucketV2::Bucket"
	const before = `{"urn":"` + urn + `","type":"aws:s3/bucketV2:BucketV2","id":"old","outputs":{"tagsAll":{"Backup":"daily"}}}`
	const after = `{"urn":"` + urn + `","type":"aws:s3/bucketV2:BucketV2","inputs":{"tags":{"Backup":"full"}}}`
	rules, err := changerules.Read(strings.NewReader(`[
		{"id":"backup","message":"Full backup enabled","resourceType":"aws:s3/bucketV2:BucketV2","path":["tagsAll","Backup"],"becomes":"full","showValues":true},
		{"id":"direct","message":"Direct tag changed","resourceType":"aws:s3/bucketV2:BucketV2","path":["tags","Backup"],"changed":true}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		"Pulumi.yaml": "name: backup\nruntime: yaml",
		"pulumi": `#!/bin/sh
set -eu
test "${PULUMI_DEBUG_COMMANDS}" = true
test "${PULUMI_ENABLE_STREAMING_JSON_PREVIEW}" = false
while test "$1" != "--event-log"; do shift; done
test -f "$2"
/bin/cat > "$2" <<'EOF'
{"resOutputsEvent":{"metadata":{"op":"update","urn":"` + urn + `","old":` + before + `,"new":{"urn":"` + urn + `","type":"aws:s3/bucketV2:BucketV2","outputs":{"tagsAll":{"Backup":"full"}}}}}}
EOF
printf '%s' '{"steps":[{"op":"update","urn":"` + urn + `","oldState":` + before + `,"newState":` + after + `}]}'
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0700); err != nil {
			t.Fatal(err)
		}
	}
	a := Adapter{changeRules: rules}
	g, err := a.Preview(t.Context(), nil, nil)
	if err != nil || len(g.Nodes) != 1 {
		t.Fatalf("want one valid node: %+v, %v", g, err)
	}
	node := g.Nodes[0]
	if node.ChangeRuleValues["backup"] != (graph.ChangeRuleValues{Before: `"daily"`, After: `"full"`}) ||
		!slices.Equal(node.ChangeRuleUnavailable, []string{"direct"}) {
		t.Fatalf("event output was not applied: %+v", node)
	}
}
