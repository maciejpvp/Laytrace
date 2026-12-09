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
	rulePlan, rules := changeRulesFixtures(t)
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
	if err := os.WriteFile(filepath.Join(root, "aws"), awsFixture, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root+string(os.PathListSeparator)+os.Getenv("PATH"))
	write("infra/cdk app/node_modules/.bin/cdk", `#!/bin/sh
set -eu
`+string(cdkFixture)+`[ -f cdk.json ] && [ "$4" = "--method=change-set" ] || exit 7
out="${10}"
printf '%s' '{"artifacts":{"Main":{"type":"aws:cloudformation:stack","properties":{"templateFile":"Main.json"}}}}' > "$out/manifest.json"
printf '%s' '{"Resources":{"Queue":{"Type":"AWS::SQS::Queue"},"Topic":{"Type":"AWS::SNS::Topic","DependsOn":"Queue"}}}' > "$out/Main.json"
printf 'Stack Main\nResources\n[+] AWS::SQS::Queue Queue\n[+] AWS::SNS::Topic Topic\n'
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
[ -f Pulumi.yaml ] && [ "$5" = "--stack=example/base/dev" ] || exit 7
printf '%s' '{"steps":[{"op":"create","urn":"urn:pulumi:dev::base::pulumi:pulumi:Stack::base-dev","newState":{"urn":"urn:pulumi:dev::base::pulumi:pulumi:Stack::base-dev","type":"pulumi:pulumi:Stack"}},{"op":"create","urn":"urn:pulumi:dev::base::example:test:Resource::Shared","newState":{"urn":"urn:pulumi:dev::base::example:test:Resource::Shared","type":"example:test:Resource"}}]}'
`)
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
	if groups["Pulumi / base/dev"] != 1 || groups["infra/cdk app (aws-cdk) / Main"] != 2 ||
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
	mixed, err := graph.ReadJSON(bytes.NewReader(readChangeReport(t, "graph.json")))
	if err != nil {
		t.Fatal(err)
	}
	coverage := mixed.ChangeRules
	if coverage == nil || !slices.Equal(coverage.Evaluated, []string{"infra/network (terraform)", "infra/network-copy (terraform)"}) ||
		!slices.Equal(coverage.Skipped, []string{"Pulumi", "infra/cdk app (aws-cdk)"}) || coverage.Rules[0].Unavailable != 6 {
		t.Fatalf("incorrect mixed rule coverage: %+v", coverage)
	}
	matches := 0
	for _, node := range mixed.Nodes {
		if slices.Contains(node.ChangeRuleMatches, "full-backup") {
			matches++
		}
	}
	if matches != 4 {
		t.Fatalf("merged report has %d full backup matches, want 4", matches)
	}
	stderr.Reset()
	if cli.Run([]string{"preview", "--provider=aws-cdk", "--no-open", "--change-rules", rules}) == 0 ||
		!strings.Contains(stderr.String(), "--change-rules requires a Terraform preview") {
		t.Fatalf("expected a Terraform coverage error: %s", &stderr)
	}
}
