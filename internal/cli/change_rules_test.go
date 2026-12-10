package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/adapters/terraform"
	"laytrace/internal/app"
	"laytrace/internal/graph"
)

func TestTerraformChangeRules(t *testing.T) {
	plan, rules := changeRulesFixtures(t)
	var logs bytes.Buffer
	cli := newTestCLI(&logs, &logs, map[string]app.Provider{"terraform": {Adapter: adapter.New(terraform.Adapter{})}})
	t.Chdir(t.TempDir())
	args := []string{"--provider=terraform", "--output=report.html", "--graph-output=graph.json"}
	render := append([]string{"render", "--input", plan}, args...)
	if cli.Run(render) != 0 {
		t.Fatal(logs.String())
	}
	if readChangeRulesGraph(t).ChangeRules != nil {
		t.Fatal("unexpected rules in a report generated without the flag")
	}
	ruleArgs := []string{"--change-rules", rules}
	if cli.Run(append(render, ruleArgs...)) != 0 {
		t.Fatal(logs.String())
	}
	rendered := readChangeRulesGraph(t)
	coverage := rendered.ChangeRules
	if coverage == nil || !slices.Equal(coverage.Evaluated, []string{"Terraform"}) ||
		len(coverage.Rules) != 3 || coverage.Rules[0].Unavailable != 3 || coverage.Rules[0].Color != "#FFAA00" || coverage.Rules[2].Unavailable != 0 {
		t.Fatalf("unexpected coverage: %+v", coverage)
	}
	for _, node := range rendered.Nodes {
		var want []string
		var unavailable []string
		var values map[string]graph.ChangeRuleValues
		switch node.Name {
		case "first":
			want = []string{"full-backup"}
			values = map[string]graph.ChangeRuleValues{"full-backup": {Before: `"daily"`, After: `"full"`}}
		case "second":
			want = []string{"full-backup"}
			values = map[string]graph.ChangeRuleValues{"full-backup": {After: `"full"`}}
		case "app":
			want = []string{"short-retention"}
		case "unknown_tag", "sensitive_tag", "planned_sensitive_tag":
			unavailable = []string{"full-backup"}
		}
		if !slices.Equal(node.ChangeRuleMatches, want) {
			t.Errorf("%s matched %v, want %v", node.Name, node.ChangeRuleMatches, want)
		}
		if !slices.Equal(node.ChangeRuleUnavailable, unavailable) {
			t.Errorf("%s unavailable rule results %v, want %v", node.Name, node.ChangeRuleUnavailable, unavailable)
		}
		if !reflect.DeepEqual(node.ChangeRuleValues, values) {
			t.Errorf("%s values %+v, want %+v", node.Name, node.ChangeRuleValues, values)
		}
	}

	html, sidecar := readChangeReport(t, "report.html"), readChangeReport(t, "graph.json")
	writeChangeTestFile(t, "invalid.json", `[{"changed":false}]`)
	if err := os.Link("graph.json", "alias.json"); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ file, message string }{
		{"invalid.json", "change rule 1"},
		{"alias.json", "change rules and output must be different files"},
	} {
		logs.Reset()
		if cli.Run(append(render, "--change-rules", test.file)) == 0 || !strings.Contains(logs.String(), test.message) {
			t.Fatalf("expected %q, got %s", test.message, &logs)
		}
		if !bytes.Equal(html, readChangeReport(t, "report.html")) || !bytes.Equal(sidecar, readChangeReport(t, "graph.json")) {
			t.Fatal("invalid configuration replaced a report")
		}
	}

	t.Run("preview matches render", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("fake Terraform uses a shell script")
		}
		t.Setenv("PATH", t.TempDir())
		t.Setenv("LAYTRACE_TEST_PLAN", plan)
		writeChangeTestFile(t, "main.tf", "")
		writeChangeTestFile(t, filepath.Join(os.Getenv("PATH"), "terraform"), `#!/bin/sh
case "$1" in
plan) printf 'plan' > "${5#-out=}" ;;
show) exec /bin/cat "$LAYTRACE_TEST_PLAN" ;;
graph) printf 'digraph {\n}\n' ;;
*) exit 7 ;;
esac
`)
		preview := append([]string{"preview", "--no-open"}, args...)
		logs.Reset()
		if cli.Run(append(preview, "--change-rules", "invalid.json")) == 0 ||
			!strings.Contains(logs.String(), "change rule 1") || strings.Contains(logs.String(), "Running Terraform plan") {
			t.Fatalf("preview must validate rules before starting Terraform: %s", &logs)
		}
		if !bytes.Equal(html, readChangeReport(t, "report.html")) || !bytes.Equal(sidecar, readChangeReport(t, "graph.json")) {
			t.Fatal("invalid preview configuration replaced a report")
		}
		if cli.Run(append(preview, ruleArgs...)) != 0 {
			t.Fatal(logs.String())
		}
		if result := readChangeRulesGraph(t); !reflect.DeepEqual(rendered, result) {
			t.Fatal("preview and render produced different graphs for the same plan")
		}
	})
}

func changeRulesFixtures(t *testing.T) (plan, rules string) {
	t.Helper()
	root, err := filepath.Abs("../../testdata/terraform")
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(root, "change-rules.plan.json"), filepath.Join(root, "change-rules.json")
}

func writeChangeTestFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0700); err != nil {
		t.Fatal(err)
	}
}

func readChangeReport(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("CANARY_RULE_")) {
		t.Fatalf("%s exposed raw plan values", path)
	}
	return data
}

func readChangeRulesGraph(t *testing.T) graph.Graph {
	t.Helper()
	return readChangeRulesGraphAt(t, "report.html", "graph.json")
}

func readChangeRulesGraphAt(t *testing.T, html, path string) graph.Graph {
	t.Helper()
	data := readChangeReport(t, path)
	sidecar, err := graph.ReadJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	_, tail, ok := bytes.Cut(readChangeReport(t, html), []byte(`<script id="laytrace-data" type="application/json">`))
	if !ok {
		t.Fatal("missing embedded graph")
	}
	embedded, _, ok := bytes.Cut(tail, []byte("</script>"))
	if !ok {
		t.Fatal("missing embedded graph terminator")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, data); err != nil || !bytes.Equal(compact.Bytes(), embedded) {
		t.Fatalf("HTML and JSON contain different graphs: %v", err)
	}
	return sidecar
}
