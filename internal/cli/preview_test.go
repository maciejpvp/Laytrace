package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"laytrace/internal/adapter"
	"laytrace/internal/adapters/pulumi"
	"laytrace/internal/app"
	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

func assertPreviewStages(t *testing.T, logs string, total int, descriptions ...string) {
	t.Helper()
	var stages []string
	for line := range strings.SplitSeq(logs, "\n") {
		if strings.HasPrefix(line, "[") {
			stages = append(stages, line)
		}
	}
	if len(stages) != len(descriptions) {
		t.Fatalf("got %d stages, expected %d:\n%s", len(stages), len(descriptions), logs)
	}
	for i, description := range descriptions {
		want := fmt.Sprintf("[%d/%d] %s", i+1, total, description)
		if !strings.HasPrefix(stages[i], want) {
			t.Fatalf("stage %d = %q, want prefix %q", i+1, stages[i], want)
		}
	}
}

func TestPulumiPreviewProgressAndDiagnostics(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Pulumi uses a shell script")
	}
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("PATH", dir)
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(contents), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("Pulumi.yaml", "name: example\nruntime: nodejs\n")
	var stdout, stderr bytes.Buffer
	cli := newPulumiCLI(&stdout, &stderr)
	args := []string{"preview", "--provider=pulumi", "--no-open"}
	stages := []string{"Checking report inputs", "Checking the Pulumi project",
		"Running Pulumi preview", "Reading Pulumi preview JSON"}
	if cli.Run(args) == 0 || !strings.Contains(stderr.String(), "Pulumi CLI not found on PATH") {
		t.Fatal(stderr.String())
	}
	assertPreviewStages(t, stderr.String(), 5, stages[:2]...)

	write("pulumi", `#!/bin/sh
printf '%s' '{"steps":[{"op":"create","urn":"urn:pulumi:dev::example::aws:iam/role:Role::test","newState":{"urn":"urn:pulumi:dev::example::aws:iam/role:Role::test","type":"aws:iam/role:Role"}}]}'
`)
	for _, withCosts := range []bool{false, true} {
		stdout.Reset()
		stderr.Reset()
		previewArgs := args
		want := append([]string(nil), stages...)
		if withCosts {
			previewArgs = append(append([]string(nil), args...), "--costs")
			want = append(want, "Estimating costs")
		}
		want = append(want, "Saving the report")
		if cli.Run(previewArgs) != 0 || !strings.Contains(stdout.String(), "Saved HTML:") ||
			strings.Contains(stdout.String(), "[1/") || strings.Contains(stderr.String(), "Saved HTML:") {
			t.Fatalf("stdout: %s\nstderr: %s", stdout.String(), stderr.String())
		}
		assertPreviewStages(t, stderr.String(), len(want), want...)
	}
	saved, err := os.ReadFile("laytrace.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range []struct {
		output, diagnostic string
		started            int
	}{
		{"echo 'no stack selected CANARY_SECRET' >&2; exit 2", "Run pulumi stack select", 3},
		{"echo 'PULUMI_ACCESS_TOKEN must be set CANARY_SECRET' >&2; exit 3", "Run pulumi login", 3},
		{"echo CANARY_SECRET >&2; exit 4", "Pulumi preview failed (exit 4). Run pulumi preview", 3},
		{"echo CANARY_SECRET", "cannot read Pulumi preview result: invalid Pulumi JSON", 4},
	} {
		write("pulumi", "#!/bin/sh\n"+failure.output+"\n")
		stderr.Reset()
		if cli.Run(args) == 0 || !strings.Contains(stderr.String(), failure.diagnostic) ||
			strings.Contains(stderr.String(), "CANARY_SECRET") {
			t.Fatal(stderr.String())
		}
		assertPreviewStages(t, stderr.String(), 5, stages[:failure.started]...)
		current, err := os.ReadFile("laytrace.html")
		if err != nil || !bytes.Equal(current, saved) {
			t.Fatalf("failed preview replaced the report: %v", err)
		}
	}
	write("pulumi", "#!/bin/sh\nexec /bin/sleep 15\n")
	for _, expired := range []bool{true, false} {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		want := "timed out"
		if !expired {
			cancel()
			want = "was canceled"
		}
		started := 0
		_, err := (pulumi.Adapter{}).Preview(ctx, func() { started++ }, nil)
		cancel()
		if err == nil || !strings.Contains(err.Error(), want) || started != 2 {
			t.Fatalf("expected %q during provider execution, got %v after %d stages", want, err, started)
		}
	}
}

func TestPulumiPreviewMultipleStacks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake Pulumi uses a shell script")
	}
	fixtures, err := filepath.Abs("../../testdata/pulumi/multi")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("PATH", root)
	t.Setenv("LAYTRACE_TEST_ROOT", root)
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(name, data, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("pulumi", []byte(`#!/bin/sh
name=${PWD##*/}
[ "$1" = preview ] && [ "$2" = --json ] && [ "$3" = --show-sames ] &&
  [ "$4" = --non-interactive ] && [ "$5" = "--stack=example/$name/dev" ] &&
  [ "$6" = --show-reads ] && [ "$7" = --refresh=true ] && [ "$8" = --show-replacement-steps ] &&
  [ "$PULUMI_ENABLE_STREAMING_JSON_PREVIEW" = false ] || exit 9
printf '%s\n' "$name" >> "$LAYTRACE_TEST_ROOT/calls"
if [ "$name" = "$LAYTRACE_TEST_FAIL_STACK" ]; then
  echo MULTI_CANARY_SECRET >&2
  exit 7
fi
/bin/cat preview.json
`))
	args := []string{"preview", "--provider=pulumi", "--no-open", "--graph-output=graph.json"}
	for _, name := range []string{"transcription", "base", "separation"} {
		folder := filepath.Join("infra with spaces", name)
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(folder, "Pulumi.yml"), []byte("name: "+name))
		input, err := os.ReadFile(filepath.Join(fixtures, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var export struct {
			Deployment struct {
				Resources []map[string]any
			}
		}
		if err := json.Unmarshal(input, &export); err != nil {
			t.Fatal(err)
		}
		steps := []map[string]any{}
		for _, resource := range export.Deployment.Resources {
			step := map[string]any{"op": "same", "urn": resource["urn"], "newState": resource, "oldState": resource}
			if resource["type"] == "pulumi:pulumi:StackReference" {
				step["op"] = "read"
				if name == "transcription" {
					delete(step, "oldState")
					delete(resource, "inputs")
					resource["id"] = "example/base/dev"
				}
			}
			steps = append(steps, step)
		}
		preview, err := json.Marshal(map[string]any{"steps": steps})
		if err != nil {
			t.Fatal(err)
		}
		write(filepath.Join(folder, "preview.json"), preview)
		args = append(args, "--project", "example/"+name+"/dev="+folder)
	}
	var stdout, stderr bytes.Buffer
	cli := newPulumiCLI(&stdout, &stderr)
	if cli.Run(args) != 0 {
		t.Fatalf("preview failed: %s", &stderr)
	}
	assertPreviewStages(t, stderr.String(), 7, "Checking report inputs", "Checking the Pulumi project",
		`Running Pulumi preview for "example/transcription/dev"`, `Running Pulumi preview for "example/base/dev"`,
		`Running Pulumi preview for "example/separation/dev"`, "Reading Pulumi preview JSON", "Saving the report")
	saved := map[string][]byte{}
	for _, name := range []string{"laytrace.html", "graph.json"} {
		data, err := os.ReadFile(name)
		if err != nil || bytes.Contains(data, []byte("MULTI_CANARY_SECRET")) {
			t.Fatalf("missing or unsafe output %s: %v", name, err)
		}
		saved[name] = data
	}
	g, err := graph.ReadJSON(bytes.NewReader(saved["graph.json"]))
	if err != nil {
		t.Fatal(err)
	}
	roots := map[string]string{}
	stacks := map[string]string{}
	for _, node := range g.Nodes {
		stacks[node.ID] = node.Stack
		if node.StackRoot {
			roots[node.Stack] = node.ID
		}
	}
	if len(roots) != 3 || g.OmittedRelations != 0 {
		t.Fatalf("incorrect combined graph: stacks=%v omitted=%d", roots, g.OmittedRelations)
	}
	links := map[string]int{}
	for _, edge := range g.Edges {
		for _, evidence := range edge.Evidence {
			if evidence.Source == "stackReference" && edge.Kind == graph.DependsOn && edge.To == roots["base/dev"] {
				links[stacks[edge.From]+"/"+edge.State]++
			}
		}
	}
	if len(links) != 3 || links["separation/dev/before"] != 1 || links["separation/dev/after"] != 1 ||
		links["transcription/dev/after"] != 1 {
		t.Fatalf("incorrect cross-stack edges: %v", links)
	}

	t.Setenv("LAYTRACE_TEST_FAIL_STACK", "base")
	stderr.Reset()
	if cli.Run(args) == 0 || !strings.Contains(stderr.String(), `Pulumi preview for "example/base/dev" failed (exit 7)`) ||
		strings.Contains(stderr.String(), "MULTI_CANARY_SECRET") {
		t.Fatalf("unexpected failure diagnostic: %s", &stderr)
	}
	for _, project := range []string{"dev=.", "example/base/dev=missing", "example/extra/dev=missing"} {
		if cli.Run(append(slices.Clone(args), "--project", project)) == 0 {
			t.Fatalf("accepted invalid project %q", project)
		}
	}
	calls, err := os.ReadFile("calls")
	if err != nil || string(calls) != "transcription\nbase\nseparation\ntranscription\nbase\n" {
		t.Fatalf("unexpected preview calls: %q, %v", calls, err)
	}
	for name, previous := range saved {
		data, err := os.ReadFile(name)
		if err != nil || !bytes.Equal(data, previous) {
			t.Fatalf("failed preview replaced %s: %v", name, err)
		}
	}
}

func TestPreviewRejectsUnexpectedStageCount(t *testing.T) {
	for _, calls := range []int{0, 2} {
		t.Run(fmt.Sprint(calls), func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "preview.html")
			var logs bytes.Buffer
			cli := newTestCLI(&logs, &logs, map[string]app.Provider{
				"test": {Adapter: adapter.New(stubAdapter{
					stages: []string{"Running fixture preview"},
					preview: func(_ context.Context, advance func(), _ *cost.Inventory) (graph.Graph, error) {
						for range calls {
							advance()
						}
						return graph.Graph{SchemaVersion: 1}, nil
					},
				})},
			})
			if cli.Run([]string{"preview", "--provider=test", "--output", output, "--no-open"}) == 0 ||
				!strings.Contains(logs.String(), "adapter did not follow its declared preview stages") {
				t.Fatalf("unexpected preview result: %s", logs.String())
			}
			if _, err := os.Stat(output); !os.IsNotExist(err) {
				t.Fatalf("expected no report, got %v", err)
			}
		})
	}
}

func TestPreviewGraphOutputErrors(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "report.html")
	sidecar := filepath.Join(dir, "graph.json")
	if err := os.WriteFile(report, []byte("existing report"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(report, sidecar); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	calls := 0
	cli := newTestCLI(&logs, &logs, map[string]app.Provider{"pulumi": {Adapter: adapter.New(stubAdapter{preview: func(context.Context, func(), *cost.Inventory) (graph.Graph, error) {
		calls++
		return graph.Graph{SchemaVersion: 1}, nil
	}})}})
	args := []string{"preview", "--provider=pulumi", "--no-open", "--output", report, "--graph-output"}
	if cli.Run(append(args, sidecar)) == 0 || calls != 0 || !strings.Contains(logs.String(), "must be different files") {
		t.Fatal("preview did not reject aliased output paths:", logs.String())
	}
	data, err := os.ReadFile(report)
	if err != nil || string(data) != "existing report" {
		t.Fatal("collision changed existing report:", err)
	}
	rules := filepath.Join(dir, "rules.json")
	if err := os.WriteFile(rules, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	logs.Reset()
	if cli.Run(append(args, rules, "--costs", "--cost-rules", rules)) == 0 ||
		calls != 0 || !strings.Contains(logs.String(), "cost rules and output must be different files") {
		t.Fatal("preview did not protect the pricing input:", logs.String())
	}
	logs.Reset()
	if cli.Run(append(args, filepath.Join(dir, "missing", "graph.json"))) == 0 ||
		!strings.Contains(logs.String(), "Saved HTML:") || !strings.Contains(logs.String(), "cannot save graph") || calls != 1 {
		t.Fatal("preview did not identify the partial result:", logs.String())
	}
	data, err = os.ReadFile(report)
	if err != nil || !bytes.Contains(data, []byte(`"previewProvider":"pulumi"`)) {
		t.Fatal("partial result did not include the HTML:", err)
	}
}

func TestPreview(t *testing.T) {
	launcher := "xdg-open"
	if runtime.GOOS == "darwin" {
		launcher = "open"
	} else if runtime.GOOS == "windows" {
		t.Skip("fake CLI tools require a POSIX shell")
	}
	fixture, err := os.ReadFile("../../testdata/pulumi/preview.json")
	if err != nil {
		t.Fatal(err)
	}
	var preview struct {
		Steps []json.RawMessage `json:"steps"`
	}
	if err := json.Unmarshal(fixture, &preview); err != nil {
		t.Fatal(err)
	}
	preview.Steps = append(preview.Steps, json.RawMessage(`{"op":"delete","urn":"urn:pulumi:dev::example::aws:sqs/queue:Queue::obsolete","oldState":{"urn":"urn:pulumi:dev::example::aws:sqs/queue:Queue::obsolete","type":"aws:sqs/queue:Queue"}}`))
	fixture, err = json.Marshal(preview)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	project := filepath.Join(dir, "project with spaces #1")
	tools := filepath.Join(dir, "tools")
	previewDir := filepath.Join(dir, "preview=location")
	for _, path := range []string{project, tools, previewDir} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(project, "Pulumi.yaml"), "name: example\nruntime: go\n")
	write(filepath.Join(dir, "preview.json"), string(fixture))
	write(filepath.Join(tools, "pulumi"), `#!/bin/sh
set -eu
test "$*" = 'preview --json --show-sames --non-interactive --refresh=true --show-replacement-steps'
test "$PULUMI_ENABLE_STREAMING_JSON_PREVIEW" = false
test -f Pulumi.yaml
exec /bin/cat "$TEST_PREVIEW"
`)
	write(filepath.Join(tools, launcher), "#!/bin/sh\nprintf '%s' \"$1\" > \"$TEST_OPENED\"\n")
	opened := filepath.Join(dir, "opened")
	t.Setenv("PATH", tools)
	t.Setenv("TMPDIR", previewDir)
	t.Setenv("PULUMI_ENABLE_STREAMING_JSON_PREVIEW", "true")
	t.Setenv("TEST_PREVIEW", filepath.Join(dir, "preview.json"))
	t.Setenv("TEST_OPENED", opened)
	t.Chdir(project)
	var logs bytes.Buffer
	cli := newPulumiCLI(&logs, &logs)
	if cli.Run([]string{"preview", "--provider=pulumi"}) != 0 {
		t.Fatal(logs.String())
	}
	output := filepath.Join(project, "laytrace.html")
	data, err := os.ReadFile(output)
	if err != nil || !strings.Contains(string(data), `"change":"create"`) || !strings.Contains(string(data), `"change":"unchanged"`) || !strings.Contains(string(data), `"change":"delete"`) || strings.Contains(string(data)+logs.String(), "CANARY_SECRET") {
		t.Fatal("missing preview statuses, HTML, or leaked secrets", err)
	}
	if !bytes.Contains(data, []byte(`id="laytrace-root"`)) {
		t.Fatal("preview is missing the viewer root")
	}
	rendered := filepath.Join(dir, "rendered.html")
	if cli.Run([]string{"render", "--provider=pulumi", "--input", filepath.Join(dir, "preview.json"), "--output", rendered}) != 0 {
		t.Fatal(logs.String())
	}
	same, err := os.ReadFile(rendered)
	if err != nil || !bytes.Equal(same, data) {
		t.Fatal("preview and render produced different HTML for the same preview", err)
	}
	uri, err := os.ReadFile(opened)
	if err != nil || !strings.HasPrefix(string(uri), "file:///") || !strings.Contains(string(uri), "%20%231/laytrace.html") {
		t.Fatalf("browser did not receive an escaped file URL: %s, %v", uri, err)
	}
	if err := os.Remove(opened); err != nil {
		t.Fatal(err)
	}
	if cli.Run([]string{"preview", "--provider=pulumi", "--no-open", "--offline", "--output", "custom.html"}) != 0 {
		t.Fatal(logs.String())
	}
	offline, err := os.ReadFile("custom.html")
	if err != nil || !bytes.Contains(offline, []byte("atob(")) || bytes.Contains(offline, []byte("https://cdn.jsdelivr.net")) {
		t.Fatal("--offline preview did not embed the viewer", err)
	}
	if _, err := os.Stat(opened); !os.IsNotExist(err) {
		t.Fatal("--no-open opened browser")
	}
	write(filepath.Join(tools, launcher), "#!/bin/sh\nexit 1\n")
	if cli.Run([]string{"preview", "--provider=pulumi"}) != 0 || !strings.Contains(logs.String(), "open the saved HTML manually") {
		t.Fatal("browser failure must preserve successful generation")
	}
	for _, failure := range []string{"#!/bin/sh\necho CANARY_SECRET >&2\nexit 1\n", "#!/bin/sh\nprintf CANARY_SECRET\n"} {
		write(filepath.Join(tools, "pulumi"), failure)
		logs.Reset()
		if cli.Run([]string{"preview", "--provider=pulumi"}) == 0 || strings.Contains(logs.String(), "CANARY_SECRET") {
			t.Fatal("missing or unsafe preview error")
		}
		unchanged, _ := os.ReadFile(output)
		if !bytes.Equal(unchanged, data) {
			t.Fatal("failed preview overwrote existing HTML")
		}
	}
	for _, args := range [][]string{{"preview", "--provider=pulumi", "--unknown=CANARY_SECRET"}, {"preview", "positional"}, {"preview", "--provider=pulumi", "--output", "Pulumi.yaml"}} {
		logs.Reset()
		if cli.Run(args) == 0 || strings.Contains(logs.String(), "CANARY_SECRET") {
			t.Fatal("accepted invalid flags or leaked arguments")
		}
	}
	t.Chdir(dir)
	if cli.Run([]string{"preview", "--provider=pulumi"}) == 0 {
		t.Fatal("accepted directory without a Pulumi project")
	}
}
