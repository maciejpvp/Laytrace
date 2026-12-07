package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/adapters/terraform"
	"laytrace/internal/app"
)

func TestTerraformPreview(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Terraform uses a shell script")
	}
	fixture, err := filepath.Abs("../../testdata/terraform/shop.plan.json")
	if err != nil {
		t.Fatal(err)
	}
	dependencies, err := filepath.Abs("../../testdata/terraform/shop.plan.dot")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "project with spaces")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	t.Setenv("TMPDIR", dir)
	t.Setenv("LAYTRACE_TEST_FIXTURE", fixture)
	t.Setenv("LAYTRACE_TEST_DEPENDENCIES", dependencies)
	t.Setenv("TF_WORKSPACE", "dev")
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(contents), 0700); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}

	var stdout, stderr bytes.Buffer
	cli := newTestCLI(&stdout, &stderr, map[string]app.Provider{"terraform": {Adapter: adapter.New(terraform.Adapter{})}})
	args := []string{"preview", "--provider=terraform", "--no-open", "--graph-output", "graph.json"}
	stages := []string{"Checking report inputs", "Checking the Terraform project",
		"Running Terraform plan", "Reading Terraform plan JSON", "Saving the report"}
	if cli.Run(args) == 0 || !strings.Contains(stderr.String(), "containing a .tf or .tf.json file") {
		t.Fatal(stderr.String())
	}
	write("main.tf.json", "{}")
	stderr.Reset()
	if cli.Run(args) == 0 || !strings.Contains(stderr.String(), "Terraform CLI not found on PATH") {
		t.Fatal(stderr.String())
	}
	assertPreviewStages(t, stderr.String(), 5, stages[:2]...)
	write("terraform", `#!/bin/sh
case "$1" in
plan)
  [ "$#" -eq 6 ] && [ "$2" = "-input=false" ] && [ "$3" = "-no-color" ] &&
    [ "$4" = "-detailed-exitcode" ] && [ "$6" = "-refresh=true" ] && [ "$TF_WORKSPACE" = "dev" ] || exit 7
  echo 'CANARY_TERRAFORM_SECRET' >&2
  echo 'CANARY_TERRAFORM_SECRET'
  if [ "$PLAN_EXIT" = 1 ]; then
    echo 'Backend initialization required' >&2
    exit 1
  fi
  printf 'temporary plan' > "${5#-out=}" || exit 7
  exit "$PLAN_EXIT"
  ;;
show)
  [ "$#" -eq 3 ] && [ "$2" = "-json" ] && [ -f "$3" ] || exit 7
  echo 'CANARY_TERRAFORM_SECRET' >&2
  case "$SHOW_MODE" in
    failure) exit 3 ;;
    malformed) echo 'CANARY_TERRAFORM_SECRET'; exit 0 ;;
  esac
  exec /bin/cat "$LAYTRACE_TEST_FIXTURE"
  ;;
graph)
  [ "$#" -eq 3 ] && [ "$2" = "-type=plan" ] && [ -f "${3#-plan=}" ] || exit 7
  echo 'CANARY_TERRAFORM_SECRET' >&2
  case "$GRAPH_MODE" in
    failure) exit 3 ;;
    malformed) echo 'CANARY_TERRAFORM_SECRET'; exit 0 ;;
  esac
  exec /bin/cat "$LAYTRACE_TEST_DEPENDENCIES"
  ;;
*) exit 7 ;;
esac
`)
	checkPrivate := func() {
		t.Helper()
		if strings.Contains(stdout.String()+stderr.String(), "CANARY_TERRAFORM_SECRET") {
			t.Fatal("Terraform diagnostics exposed plaintext")
		}
		if files, err := filepath.Glob("laytrace-terraform-*"); len(files) > 0 || err != nil {
			t.Fatalf("temporary Terraform artifacts remain: %v, %v", files, err)
		}
	}
	for _, code := range []string{"0", "2"} {
		t.Setenv("PLAN_EXIT", code)
		stderr.Reset()
		if cli.Run(args) != 0 {
			t.Fatal(stderr.String())
		}
		assertPreviewStages(t, stderr.String(), 5, stages...)
		checkPrivate()
	}
	html, graph := read("laytrace.html"), read("graph.json")
	if bytes.Contains(html, []byte("CANARY_TERRAFORM_SECRET")) || bytes.Contains(graph, []byte("CANARY_TERRAFORM_SECRET")) ||
		!bytes.Contains(graph, []byte(`"previewProvider": "terraform"`)) ||
		!bytes.Contains(graph, []byte(`"replacementOrder": "create-before-delete"`)) ||
		!bytes.Contains(html, []byte(`"replacementOrder":"delete-before-create"`)) ||
		!bytes.Contains(html, []byte(`settings[0].name`)) ||
		!bytes.Contains(graph, []byte(`"source": "terraform_plan_graph"`)) {
		t.Fatal("invalid or unsafe Terraform preview")
	}
	for _, test := range []struct {
		planExit, showMode, graphMode, diagnostic string
		stageCount                                int
	}{
		{"1", "", "", "Run terraform init", 3},
		{"2", "failure", "", "Terraform show failed (exit 3)", 4},
		{"2", "malformed", "", "cannot read Terraform preview result", 4},
		{"2", "", "failure", "Terraform graph failed (exit 3)", 4},
		{"2", "", "malformed", "expected a Terraform dependency graph", 4},
	} {
		t.Setenv("PLAN_EXIT", test.planExit)
		t.Setenv("SHOW_MODE", test.showMode)
		t.Setenv("GRAPH_MODE", test.graphMode)
		stderr.Reset()
		if cli.Run(args) == 0 || !strings.Contains(stderr.String(), test.diagnostic) {
			t.Fatal(stderr.String())
		}
		assertPreviewStages(t, stderr.String(), 5, stages[:test.stageCount]...)
		checkPrivate()
		if !bytes.Equal(html, read("laytrace.html")) || !bytes.Equal(graph, read("graph.json")) {
			t.Fatal("failed Terraform preview replaced a report")
		}
	}

	write("cost-plan.json", terraformCostPlan)
	t.Setenv("LAYTRACE_TEST_FIXTURE", "cost-plan.json")
	t.Setenv("PLAN_EXIT", "2")
	t.Setenv("SHOW_MODE", "")
	t.Setenv("GRAPH_MODE", "")
	stderr.Reset()
	checkTerraformCostReport(t, cli, &stderr, "preview", "--no-open")
	assertPreviewStages(t, stderr.String(), 6, append(stages[:4], "Estimating costs", "Saving the report")...)
	checkPrivate()
}
