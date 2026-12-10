package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/adapters/awscdk"
	"laytrace/internal/adapters/pulumi"
	"laytrace/internal/adapters/terraform"
	"laytrace/internal/app"
	"laytrace/internal/graph"
)

func TestPreviewSelectedTargetsTogether(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake providers use shell scripts")
	}
	fixtures, err := filepath.Abs("../../testdata/terraform")
	if err != nil {
		t.Fatal(err)
	}
	rulePlan, terraformRules := changeRulesFixtures(t)
	baseRules, err := os.ReadFile(terraformRules)
	if err != nil {
		t.Fatal(err)
	}
	cdkFixture, err := os.ReadFile("../../testdata/cdk/change-set-preflight.sh")
	if err != nil {
		t.Fatal(err)
	}
	awsFixture, err := os.ReadFile("../../testdata/cdk/describe-stacks.sh")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("PATH", root)
	t.Setenv("LAYTRACE_TEST_FIXTURES", fixtures)
	write := func(name, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(contents), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("infra/cdk app/cdk.json", "{}")
	write("aws", `#!/bin/sh
if [ "$1 $2" = "sts get-caller-identity" ]; then
  printf '%s' '{"Account":"123456789012"}'
  exit
fi
if [ "$1 $2" = "cloudformation get-template" ]; then
  if [ "${LAYTRACE_TEST_DENY_TEMPLATE:-}" = 1 ]; then
    printf 'AccessDenied\n' >&2
    exit 1
  fi
  printf '%s' '{"TemplateBody":{"Resources":{"Bucket":{"Type":"AWS::S3::Bucket","Properties":{"Tags":[{"Key":"Backup","Value":"daily"}]}}}}}'
  exit
fi
`+string(awsFixture))
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	write("infra/cdk app/node_modules/.bin/cdk", `#!/bin/sh
set -eu
`+string(cdkFixture)+`[ -f cdk.json ] || exit 7
out="${10}"
printf '%s' '{"artifacts":{"Main":{"type":"aws:cloudformation:stack","environment":"aws://123456789012/eu-west-1","properties":{"templateFile":"Main.json"}}}}' > "$out/manifest.json"
printf '%s' '{"Resources":{"Queue":{"Type":"AWS::SQS::Queue"},"Topic":{"Type":"AWS::SNS::Topic","DependsOn":"Queue"},"Bucket":{"Type":"AWS::S3::Bucket","Properties":{"Tags":[{"Key":"Backup","Value":"full"}]}}}}' > "$out/Main.json"
printf 'Stack Main\nResources\n[+] AWS::SQS::Queue Queue\n[+] AWS::SNS::Topic Topic\n[~] AWS::S3::Bucket Bucket\n'
`)
	write("infra/network/main.tf", "")
	write("infra/network-copy/main.tf", "")
	write("terraform", `#!/bin/sh
[ -f main.tf ] || exit 7
case "$1" in
	plan) [ -z "$LAYTRACE_TEST_FAIL_TERRAFORM" ] || exit 1; printf plan > "${5#-out=}" ;;
	show) exec /bin/cat "${LAYTRACE_TEST_PLAN:-$LAYTRACE_TEST_FIXTURES/shop.plan.json}" ;;
	graph) exec /bin/cat "$LAYTRACE_TEST_FIXTURES/shop.plan.dot" ;;
	*) exit 7 ;;
esac
`)
	write("infra/base/Pulumi.yaml", "name: base")
	write("pulumi", `#!/bin/sh
[ -f Pulumi.yaml ] || exit 7
printf '%s' '{"steps":[{"op":"create","urn":"urn:pulumi:dev::base::pulumi:pulumi:Stack::base-dev","newState":{"urn":"urn:pulumi:dev::base::pulumi:pulumi:Stack::base-dev","type":"pulumi:pulumi:Stack"}},{"op":"create","urn":"urn:pulumi:dev::base::aws:s3/bucketV2:BucketV2::Shared","newState":{"urn":"urn:pulumi:dev::base::aws:s3/bucketV2:BucketV2::Shared","type":"aws:s3/bucketV2:BucketV2","inputs":{"tags":{"Backup":"full"}}}}]}'
`)
	rules := filepath.Join(root, "mixed-rules.json")
	write(rules, strings.TrimSuffix(strings.TrimSpace(string(baseRules)), "]")+`,
{"id":"cdk-backup","message":"CDK backup enabled","resourceType":"AWS::S3::Bucket","path":["Tags","Backup"],"becomes":"full","showValues":true},
{"id":"pulumi-backup","message":"Pulumi backup enabled","resourceType":"aws:s3/bucketV2:BucketV2","path":["tags","Backup"],"becomes":"full","showValues":true}
]`)
	var stdout, stderr bytes.Buffer
	cli := newTestCLI(&stdout, &stderr, map[string]app.Provider{
		"pulumi":    {Adapter: adapter.New(pulumi.Adapter{})},
		"terraform": {Adapter: adapter.New(terraform.Adapter{})},
		"aws-cdk":   {Adapter: adapter.New(awscdk.Adapter{})},
	})
	args := []string{"preview", "--no-open", "--graph-output=graph.json",
		"--cdk-diff-method=change-set",
		"--project", "example/base/dev=infra/base", "--target", "aws-cdk=infra/cdk app",
		"--target", "terraform=infra/network", "--target", "terraform=infra/network-copy",
	}
	if cli.Run(args) != 0 {
		t.Fatalf("mixed preview failed: %s", &stderr)
	}
	graphJSON, err := os.ReadFile("graph.json")
	if err != nil {
		t.Fatal(err)
	}
	g, err := graph.ReadJSON(bytes.NewReader(graphJSON))
	if err != nil || g.PreviewProvider != "mixed" || g.CDKDiffMethod != "change-set" {
		t.Fatalf("invalid mixed graph: %v", err)
	}
	groups := map[string]int{}
	for _, node := range g.Nodes {
		groups[node.Stack]++
	}
	result, err := g.Query(graph.QueryOptions{Change: graph.Replace})
	if err != nil || result.Total != 4 || !strings.Contains(result.Coverage, "CloudFormation change set") {
		t.Fatalf("unexpected mixed replacement coverage: %+v, %v", result, err)
	}
	for _, node := range result.Resources {
		if node.ReplacementOrder == "" {
			t.Fatalf("mixed preview lost replacement order: %+v", node)
		}
	}
	if groups["Pulumi / base/dev"] != 1 || groups["infra/cdk app (aws-cdk) / Main"] != 3 ||
		groups["infra/network (terraform)"] == 0 || groups["infra/network-copy (terraform)"] != groups["infra/network (terraform)"] {
		t.Fatalf("incorrect project grouping: %v", groups)
	}
	html, err := os.ReadFile("laytrace.html")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LAYTRACE_TEST_FAIL_TERRAFORM", "1")
	stderr.Reset()
	if cli.Run(args) == 0 || !strings.Contains(stderr.String(), "infra/network (terraform): Terraform plan failed") {
		t.Fatalf("expected a project-specific failure: %s", &stderr)
	}
	for name, previous := range map[string][]byte{"laytrace.html": html, "graph.json": graphJSON} {
		current, err := os.ReadFile(name)
		if err != nil || !bytes.Equal(current, previous) {
			t.Fatalf("failed preview replaced %s: %v", name, err)
		}
	}

	t.Setenv("LAYTRACE_TEST_FAIL_TERRAFORM", "")
	t.Setenv("LAYTRACE_TEST_PLAN", rulePlan)
	stderr.Reset()
	if cli.Run(append(args, "--change-rules", rules)) != 0 {
		t.Fatalf("mixed preview with rules failed: %s", &stderr)
	}
	mixed := readChangeRulesGraphAt(t, "laytrace.html", "graph.json")
	coverage := mixed.ChangeRules
	if coverage == nil || !slices.Equal(coverage.Evaluated, []string{"Pulumi / example/base/dev", "infra/cdk app (aws-cdk) / Main", "infra/network (terraform)", "infra/network-copy (terraform)"}) ||
		len(coverage.Skipped) != 0 || coverage.Rules[0].Unavailable != 6 {
		t.Fatalf("incorrect mixed rule coverage: %+v", coverage)
	}
	matches := map[string]int{}
	for _, node := range mixed.Nodes {
		for _, id := range node.ChangeRuleMatches {
			matches[id]++
		}
		if node.Name == "Bucket" && node.ChangeRuleValues["cdk-backup"] != (graph.ChangeRuleValues{Before: `"daily"`, After: `"full"`}) {
			t.Errorf("incorrect CDK values: %+v", node.ChangeRuleValues)
		}
	}
	if matches["full-backup"] != 4 || matches["cdk-backup"] != 1 || matches["pulumi-backup"] != 1 {
		t.Fatalf("incorrect mixed rule matches: %v", matches)
	}

	t.Run("invalid rules preserve mixed reports", func(t *testing.T) {
		html := readChangeReport(t, "laytrace.html")
		sidecar := readChangeReport(t, "graph.json")
		write("invalid-rules.json", `[{"changed":false}]`)
		stderr.Reset()
		if cli.Run(append(args, "--change-rules", "invalid-rules.json")) == 0 ||
			!strings.Contains(stderr.String(), "change rule 1") || strings.Contains(stderr.String(), "Running Pulumi preview") {
			t.Fatalf("invalid rules reached a provider: %s", &stderr)
		}
		if !bytes.Equal(html, readChangeReport(t, "laytrace.html")) || !bytes.Equal(sidecar, readChangeReport(t, "graph.json")) {
			t.Fatal("invalid rules replaced a report")
		}
	})
	t.Run("CDK template with unreadable deployed stack", func(t *testing.T) {
		t.Chdir(filepath.Join(root, "infra/cdk app"))
		t.Setenv("LAYTRACE_TEST_DENY_TEMPLATE", "1")
		if cli.Run([]string{"preview", "--provider=aws-cdk", "--no-open", "--change-rules", rules, "--graph-output=graph.json"}) != 0 {
			t.Fatal(stderr.String())
		}
		g := readChangeRulesGraphAt(t, "laytrace.html", "graph.json")
		if len(g.ChangeRules.Evaluated) != 0 || !slices.Equal(g.ChangeRules.Skipped, []string{"Main"}) {
			t.Fatalf("expected the CDK stack to be skipped: %+v", g.ChangeRules)
		}
		found := false
		for _, node := range g.Nodes {
			if node.Name != "Bucket" {
				continue
			}
			found = true
			if !slices.Equal(node.ChangeRuleUnavailable, []string{"cdk-backup"}) || len(node.ChangeRuleMatches) != 0 {
				t.Errorf("missing baseline produced an incorrect result: %+v", node)
			}
		}
		if !found {
			t.Fatal("preview dropped the bucket")
		}
	})
	t.Run("active Pulumi stack", func(t *testing.T) {
		t.Chdir(filepath.Join(root, "infra/base"))
		if cli.Run([]string{"preview", "--provider=pulumi", "--no-open", "--change-rules", rules, "--graph-output=graph.json"}) != 0 {
			t.Fatal(stderr.String())
		}
		g := readChangeRulesGraphAt(t, "laytrace.html", "graph.json")
		if !slices.Equal(g.ChangeRules.Evaluated, []string{"Pulumi"}) || len(g.Nodes) != 1 ||
			!slices.Equal(g.Nodes[0].ChangeRuleMatches, []string{"pulumi-backup"}) {
			t.Fatalf("expected backup rule on the active Pulumi stack: %+v", g)
		}
	})
}
