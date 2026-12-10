package awscdk

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/changerules"
	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

func TestStackChangeRules(t *testing.T) {
	rules, err := changerules.Read(strings.NewReader(`[
		{"id":"backup","message":"Backup enabled","resourceType":"AWS::S3::Bucket","path":["Tags","Backup"],"becomes":"full","showValues":true},
		{"id":"tags","message":"Tags changed","resourceType":"AWS::S3::Bucket","path":["Tags"],"changed":true},
		{"id":"property","message":"Property changed","resourceType":"AWS::S3::Bucket","path":["BucketName"],"changed":true,"showValues":true}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	a := (Adapter{}).WithChangeRules(rules).(Adapter)
	read := func(properties string) template {
		t.Helper()
		if properties == "" {
			return template{}
		}
		doc, err := readTemplate(strings.NewReader(`{"Resources":{"Bucket":{"Type":"AWS::S3::Bucket","Properties":` + properties + `}}}`))
		if err != nil {
			t.Fatal(err)
		}
		return doc
	}
	const daily = `{"Tags":[{"Key":"Backup","Value":"daily"},{"Key":"Team","Value":"ops"}],"BucketName":"old"}`
	const full = `{"Tags":[{"Key":"Team","Value":"ops"},{"Key":"Backup","Value":"full"}],"BucketName":"synthetic-canary"}`
	for _, tt := range []struct {
		name, old, next      string
		change               graph.Change
		matches, unavailable []string
		values               graph.ChangeRuleValues
		unreadable           bool
	}{
		{name: "update", old: daily, next: full, change: graph.Update, matches: []string{"backup", "tags", "property"}, values: graph.ChangeRuleValues{Before: `"daily"`, After: `"full"`}},
		{name: "reordered", old: daily, next: `{"Tags":[{"Key":"Team","Value":"ops"},{"Key":"Backup","Value":"daily"}],"BucketName":"old"}`, change: graph.Update},
		{name: "new stack", next: full, change: graph.Create, matches: []string{"backup", "tags", "property"}, values: graph.ChangeRuleValues{After: `"full"`}},
		{name: "unknown baseline", next: full, change: graph.Create, unreadable: true, unavailable: []string{"backup", "tags", "property"}},
		{name: "deleted resource", old: full, change: graph.Delete, matches: []string{"tags", "property"}},
		{name: "intrinsic tag", old: daily, next: `{"Tags":[{"Key":"Backup","Value":{"Ref":"Backup"}}],"BucketName":"old"}`, change: graph.Update, unavailable: []string{"backup", "tags"}},
		{name: "dynamic reference", old: daily, next: `{"Tags":[{"Key":"Backup","Value":"{{resolve:secretsmanager:canary}}"}],"BucketName":"old"}`, change: graph.Update, unavailable: []string{"backup", "tags"}},
		{name: "intrinsic tag key", old: daily, next: `{"Tags":[{"Key":{"Ref":"Key"},"Value":"full"}],"BucketName":"old"}`, change: graph.Update, unavailable: []string{"backup", "tags"}},
		{name: "unrelated intrinsic tag", old: daily, next: `{"Tags":[{"Key":"Backup","Value":"full"},{"Key":"Ref","Value":{"Fn::Sub":"${Team}"}}],"BucketName":"old"}`, change: graph.Update, matches: []string{"backup"}, unavailable: []string{"tags"}, values: graph.ChangeRuleValues{Before: `"daily"`, After: `"full"`}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			report := a.changeRules.Report()
			node := resourceNode("Stack", "Bucket", "AWS::S3::Bucket")
			node.Change = tt.change
			a.evaluateStackRules(report, "Stack", []*graph.Node{&node}, read(tt.old), read(tt.next), tt.unreadable)
			if !slices.Equal(node.ChangeRuleMatches, tt.matches) || !slices.Equal(node.ChangeRuleUnavailable, tt.unavailable) {
				t.Fatalf("incorrect rule results: %+v", node)
			}
			if _, exposed := node.ChangeRuleValues["property"]; exposed || node.ChangeRuleValues["backup"] != tt.values {
				t.Fatalf("incorrect disclosed values: %+v", node.ChangeRuleValues)
			}
		})
	}
}

func TestPreviewSharesDeployedTemplate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake providers use shell scripts")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("CDK_TEMPLATE", "different-baseline.json")
	t.Setenv("CDK_PROCESSED", "true")
	t.Setenv("CDK_PROFILE", "preview-account")
	t.Setenv("LAYTRACE_TEST_CDK_LOOKUPS", filepath.Join(dir, "calls"))
	for name, contents := range map[string]string{
		"cdk.json": "{}",
		"cdk": `#!/bin/sh
[ "$2" != --help ] || { printf '%s\n' '--method'; exit; }
[ -z "${CDK_TEMPLATE+x}${CDK_PROCESSED+x}" ] || exit 1
printf '%s' '{"artifacts":{"Main":{"type":"aws:cloudformation:stack","properties":{"templateFile":"Main.json"}}}}' > "${10}/manifest.json"
printf '%s' '{"Resources":{"Bucket":{"Type":"AWS::S3::Bucket","Properties":{"Tags":[{"Key":"Backup","Value":"full"}]}}}}' > "${10}/Main.json"
printf 'Stack Main%s\nResources\n[~] AWS::S3::Bucket Bucket\n[-] AWS::S3::Bucket Retained orphan\n' "${LAYTRACE_TEST_CDK_DIFF_ENV- (aws://123456789012/eu-west-1)}"
`,
		"aws": `#!/bin/sh
[ "$1 $2" != "sts get-caller-identity" ] || {
  [ "$3 $4 $5 $6" = "--region eu-west-1 --profile preview-account" ] || exit 1
  printf '{"Account":"%s"}' "${LAYTRACE_TEST_CDK_CALLER:-123456789012}"
  exit
}
[ "$1 $2" = "cloudformation get-template" ] || exit 1
[ "${7} ${8} ${9} ${10}" = "--region eu-west-1 --profile preview-account" ] || exit 1
printf 'get-template\n' >> "$LAYTRACE_TEST_CDK_LOOKUPS"
printf '%s' '{"TemplateBody":{"Resources":{"Bucket":{"Type":"AWS::S3::Bucket","Properties":{"Tags":[{"Key":"Backup","Value":"daily"}]}},"Retained":{"Type":"AWS::S3::Bucket","Properties":{"Tags":[{"Key":"Backup","Value":"daily"}]}}}}}'
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0700); err != nil {
			t.Fatal(err)
		}
	}
	rules, err := changerules.Read(strings.NewReader(`[
		{"id":"backup","message":"Backup changed","resourceType":"AWS::S3::Bucket","path":["Tags","Backup"],"changed":true}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	inventory := &cost.Inventory{}
	preview, err := adapter.New((Adapter{}).WithChangeRules(rules)).PreparePreview(adapter.PreviewOptions{Directory: dir}, inventory)
	if err != nil {
		t.Fatal(err)
	}
	g, err := preview.Run(t.Context(), nil)
	if err != nil || len(g.Nodes) != 2 {
		t.Fatalf("want two preview nodes: %+v, %v", g, err)
	}
	for _, node := range g.Nodes {
		if node.Name == "Bucket" && !slices.Equal(node.ChangeRuleMatches, []string{"backup"}) {
			t.Errorf("missing rule match on updated bucket: %+v", node)
		}
		if node.Name == "Retained" && (len(node.ChangeRuleMatches) != 0 || node.Change != graph.Delete || !node.Retained) {
			t.Errorf("retained resource was evaluated or lost its planned status: %+v", node)
		}
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil || string(calls) != "get-template\n" || len(inventory.Before) != 2 || len(inventory.After) != 1 {
		t.Fatalf("want one shared deployed template, got %q with inventory %+v, %v", calls, inventory, err)
	}
	for _, tt := range []struct{ name, variable, value string }{
		{"wrong account", "LAYTRACE_TEST_CDK_CALLER", "000000000000"},
		{"unknown environment", "LAYTRACE_TEST_CDK_DIFF_ENV", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(tt.variable, tt.value)
			g, err := preview.Run(t.Context(), nil)
			if err != nil || g.ChangeRules == nil || !slices.Equal(g.ChangeRules.Skipped, []string{"Main"}) ||
				g.ChangeRules.Rules[0].Unavailable != 1 {
				t.Fatalf("want one unavailable result for the unverified stack: %+v, %v", g.ChangeRules, err)
			}
			calls, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil || string(calls) != "get-template\n" {
				t.Fatalf("queried an unverified stack: %q, %v", calls, err)
			}
		})
	}
}
