package changerules

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"laytrace/internal/graph"
)

func TestEvaluate(t *testing.T) {
	rules, err := Read(strings.NewReader(`[
		{"id":"tag","message":"Backup changed","resourceType":"aws_s3_bucket","path":["tags","Backup"],"changed":true},
		{"id":"full","message":"Full backup","resourceType":"aws_s3_bucket","path":["tags","Backup"],"becomes":"full"},
		{"id":"null","message":"Explicit null","resourceType":"aws_s3_bucket","path":["tags","Backup"],"becomes":null},
		{"id":"logs","message":"Short retention","resourceType":"aws_cloudwatch_log_group","path":["retention_in_days"],"becomes":7}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, before, after, beforeSensitive, afterSensitive, unknown string
		change                                                        graph.Change
		matches                                                       []string
		unavailable                                                   bool
	}{
		{name: "add", before: `{"tags":{}}`, after: `{"tags":{"Backup":"full"}}`, matches: []string{"tag", "full"}},
		{name: "remove", before: `{"tags":{"Backup":"full"}}`, after: `{"tags":{}}`, matches: []string{"tag"}},
		{name: "change", before: `{"tags":{"Backup":"daily"}}`, after: `{"tags":{"Backup":"full"}}`, matches: []string{"tag", "full"}},
		{name: "unchanged", before: `{"tags":{"Backup":"full"}}`, after: `{"tags":{"Backup":"full","Other":"new"}}`},
		{name: "explicit null", before: `{}`, after: `{"tags":{"Backup":null}}`, matches: []string{"tag", "null"}},
		{name: "remove null", before: `{"tags":{"Backup":null}}`, after: `{}`, matches: []string{"tag"}},
		{name: "create", before: `null`, after: `{"tags":{"Backup":"full"}}`, change: graph.Create, matches: []string{"tag", "full"}},
		{name: "delete", before: `{"tags":{"Backup":"full"}}`, after: `null`, change: graph.Delete, matches: []string{"tag"}},
		{name: "unknown leaf", before: `{}`, after: `{"tags":{}}`, unknown: `{"tags":{"Backup":true}}`, unavailable: true},
		{name: "unknown parent", before: `{}`, after: `{}`, unknown: `{"tags":true}`, unavailable: true},
		{name: "sensitive before", before: `{"tags":{"Backup":"daily"}}`, after: `{"tags":{"Backup":"full"}}`, beforeSensitive: `{"tags":true}`, unavailable: true},
		{name: "sensitive after", before: `{}`, after: `{"tags":{"Backup":"full"}}`, afterSensitive: `{"tags":{"Backup":true}}`, unavailable: true},
		{name: "unrelated masks", before: `{}`, after: `{"tags":{"Backup":"full"}}`, beforeSensitive: `{"tags":{"Other":true}}`, unknown: `{"tags":{"Extra":true}}`, matches: []string{"tag", "full"}},
		{name: "missing snapshot", before: `null`, after: `{}`, unavailable: true},
		{name: "object keys only", before: `{}`, after: `{"tags":[{"Backup":"full"}]}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := graph.Node{Type: "aws_s3_bucket", Change: graph.Update}
			if test.change != "" {
				node.Change = test.change
			}
			report := rules.Report()
			rules.Evaluate(&node, report,
				snapshot(t, test.before, test.beforeSensitive, ""),
				snapshot(t, test.after, test.afterSensitive, test.unknown))
			if !slices.Equal(node.ChangeRuleMatches, test.matches) {
				t.Fatalf("got matches %v, want %v", node.ChangeRuleMatches, test.matches)
			}
			for i, entry := range report.Rules {
				if (entry.Unavailable == 1) != (test.unavailable && i < 3) {
					t.Fatalf("unexpected unavailable count for %s: %d", entry.ID, entry.Unavailable)
				}
			}
		})
	}
	for _, before := range []string{`{"retention_in_days":30}`, `{"retention_in_days":7.000}`} {
		node := graph.Node{Type: "aws_cloudwatch_log_group", Change: graph.Update}
		rules.Evaluate(&node, rules.Report(), snapshot(t, before, "", ""), snapshot(t, `{"retention_in_days":7e0}`, "", ""))
		if (len(node.ChangeRuleMatches) == 1) != strings.Contains(before, "30") {
			t.Fatalf("numeric result for %s: %v", before, node.ChangeRuleMatches)
		}
	}
}

func TestReadRejectsInvalidRules(t *testing.T) {
	const entry = `{"id":"backup","message":"Backup changed","resourceType":"aws_s3_bucket","path":["tags","Backup"],`
	for _, input := range []string{
		`null`, `{}`, `[] []`, `[null]`, `[{}` + `]`,
		`[` + entry + `"changed":false}]`,
		`[` + entry + `"changed":true,"becomes":null}]`,
		`[` + entry + `"changed":null,"becomes":null}]`,
		`[` + entry + `"becomes":[]}]`,
		`[` + entry + `"changed":true,"typo":1}]`,
		`[` + entry + `"changed":true,"color":"blue"}]`,
		`[` + entry + `"changed":true,"color":"#12x"}]`,
		`[` + entry + `"changed":true,"color":"#12345678"}]`,
		`[` + entry + `"changed":true,"color":""}]`,
		`[` + entry + `"changed":true,"showValues":"true"}]`,
		`[` + strings.Replace(entry, `["tags","Backup"]`, `[]`, 1) + `"changed":true}]`,
		`[` + entry + `"changed":true},` + entry + `"becomes":null}]`,
	} {
		if _, err := Read(strings.NewReader(input)); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
}

func TestChangeRulePresentation(t *testing.T) {
	rules, err := Read(strings.NewReader(`[
		{"id":"plain","message":"Memory changed","resourceType":"aws_lambda_function","path":["memory_size"],"changed":true},
		{"id":"blue","message":"Memory changed","resourceType":"aws_lambda_function","path":["memory_size"],"changed":true,"color":"#aBc","showValues":true},
		{"id":"red","message":"Memory changed","resourceType":"aws_lambda_function","path":["memory_size"],"changed":true,"color":"#a23def","showValues":true}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	report := rules.Report()
	if report.Rules[0].Color != "" || report.Rules[1].Color != "#AABBCC" || report.Rules[2].Color != "#A23DEF" {
		t.Fatalf("unexpected colors: %v", report.Rules)
	}
	for _, test := range []struct {
		name, before, after, beforeMask, afterMask, unknown string
		want                                                graph.ChangeRuleValues
		matches                                             []string
	}{
		{name: "any memory change", before: `{"memory_size":128}`, after: `{"memory_size":256}`, want: graph.ChangeRuleValues{Before: "128", After: "256"}},
		{name: "missing to null", before: `{}`, after: `{"memory_size":null}`, want: graph.ChangeRuleValues{After: "null"}},
		{name: "null to missing", before: `{"memory_size":null}`, after: `{}`, want: graph.ChangeRuleValues{Before: "null"}},
		{name: "empty string and zero", before: `{"memory_size":""}`, after: `{"memory_size":0}`, want: graph.ChangeRuleValues{Before: `""`, After: "0"}},
		{name: "boolean and exact number", before: `{"memory_size":false}`, after: `{"memory_size":9007199254740993}`, want: graph.ChangeRuleValues{Before: "false", After: "9007199254740993"}},
		{name: "object stays private", before: `{"memory_size":{"private":"secret"}}`, after: `{"memory_size":128}`, matches: []string{"plain", "blue", "red"}},
		{name: "array stays private", before: `{"memory_size":[1]}`, after: `{"memory_size":[2]}`, matches: []string{"plain", "blue", "red"}},
		{name: "sensitive before stays private", before: `{"memory_size":"secret"}`, after: `{"memory_size":128}`, beforeMask: `{"memory_size":true}`},
		{name: "sensitive after stays private", before: `{"memory_size":128}`, after: `{"memory_size":"secret"}`, afterMask: `{"memory_size":true}`},
		{name: "unknown after stays private", before: `{"memory_size":128}`, after: `{"memory_size":256}`, unknown: `{"memory_size":true}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := graph.Node{Type: "aws_lambda_function", Change: graph.Update}
			rules.Evaluate(&node, rules.Report(),
				snapshot(t, test.before, test.beforeMask, ""), snapshot(t, test.after, test.afterMask, test.unknown))
			wantMatches := test.matches
			if test.want != (graph.ChangeRuleValues{}) {
				wantMatches = []string{"plain", "blue", "red"}
			}
			if !slices.Equal(node.ChangeRuleMatches, wantMatches) {
				t.Fatalf("matches %v, want %v", node.ChangeRuleMatches, wantMatches)
			}
			for _, id := range []string{"blue", "red"} {
				if got := node.ChangeRuleValues[id]; got != test.want {
					t.Errorf("values for %s: %+v, want %+v", id, got, test.want)
				}
			}
			if _, ok := node.ChangeRuleValues["plain"]; ok {
				t.Fatal("rule without showValues exposed values")
			}
		})
	}
}

func snapshot(t *testing.T, values, sensitive, unknown string) Snapshot {
	t.Helper()
	snapshot := Snapshot{Sensitive: json.RawMessage(sensitive), Unknown: json.RawMessage(unknown)}
	if err := json.Unmarshal([]byte(values), &snapshot.Values); err != nil {
		t.Fatal(err)
	}
	return snapshot
}
