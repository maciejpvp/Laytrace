package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiagramCommands(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "architecture.html")
	input := "../../docs/examples/architecture.example.json"
	var out, logs bytes.Buffer
	cli := newTestCLI(&out, &logs, nil)
	if cli.Run([]string{"diagram", "--list-icons"}) != 0 {
		t.Fatal(logs.String())
	}
	var catalog []string
	var schema struct {
		Defs map[string]struct{ Enum []string } `json:"$defs"`
	}
	data, err := os.ReadFile("../../skills/laytrace-diagram/references/schema.json")
	if err != nil || json.Unmarshal(data, &schema) != nil || json.Unmarshal(out.Bytes(), &catalog) != nil || len(catalog) == 0 || !slices.Equal(catalog, schema.Defs["icon"].Enum) {
		t.Fatal("skill schema and supported icons differ")
	}
	out.Reset()
	if cli.Run([]string{"diagram", input, "-o", report}) != 0 {
		t.Fatal(logs.String())
	}
	var result struct {
		Output    string
		Workflows []struct{ ID, Name string }
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Output != report || len(result.Workflows) != 2 || result.Workflows[0].ID != "image-processing" || result.Workflows[1].Name != "Image search" {
		t.Fatal(out.String())
	}
	html, err := os.ReadFile(report)
	if err != nil || !bytes.Contains(html, []byte(`id="laytrace-diagram"`)) || bytes.Contains(html, []byte("cdn.jsdelivr.net")) {
		t.Fatal("expected offline diagram")
	}

	dangling := filepath.Join(dir, "dangling.json")
	broken := `{"schemaVersion":1,"title":"Test","nodes":[{"id":"a","name":"A"}],"connections":[{"from":"a","to":"absent","label":"Call"}]}`
	if err := os.WriteFile(dangling, []byte(broken), 0600); err != nil {
		t.Fatal(err)
	}
	badReport := filepath.Join(dir, "tampered.html")
	if err := os.WriteFile(badReport, []byte(`<script type="application/json" id="laytrace-diagram">`+broken+`</script>`), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "existing.png")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LAYTRACE_BROWSER", filepath.Join(dir, "missing"))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"diagram", dangling, "-o", report}, "connections[0].to"},
		{[]string{"snapshot", badReport, "-o", target}, "connections[0].to"},
		{[]string{"diagram", report, "-o", report}, "different files"},
		{[]string{"diagram", target, "-o", report}, "json"},
		{[]string{"snapshot", report, "-o", target, "--workflow", "unknown"}, "image-processing, search"},
		{[]string{"snapshot", report, "-o", target, "--size", "5000x240"}, "--size"},
		{[]string{"snapshot", report, "-o", target, "--theme", "red"}, "--theme"},
		{[]string{"snapshot", report, "-o", target}, "LAYTRACE_BROWSER"},
		{[]string{"snapshot", input, "-o", target}, "unsupported report"},
		{[]string{"snapshot", report, "-o", report}, "different files"},
	} {
		out.Reset()
		logs.Reset()
		if cli.Run(tc.args) == 0 || out.Len() != 0 || !strings.Contains(logs.String(), tc.want) {
			t.Errorf("%v stdout=%s stderr=%s", tc.args, out.String(), logs.String())
		}
		after, err := os.ReadFile(report)
		if err != nil || !bytes.Equal(after, html) {
			t.Fatal("report changed on failure")
		}
		png, err := os.ReadFile(target)
		if err != nil || string(png) != "original" {
			t.Fatal("PNG changed on failure")
		}
	}
}
