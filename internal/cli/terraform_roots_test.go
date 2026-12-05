package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTerraformRoots(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	files := map[string]string{
		"infra/main.tf":                  "module \"api\" { source = \"./shared/api\" }",
		"infra/shared/api/main.tf.json":  `{"module":{"worker":{"source":"../../worker"}}}`,
		"infra/worker/main.tf":           "module \"external\" { source = \"org/example/aws\" }",
		"infra/modules/standalone/tf.tf": "terraform {}",
		"network/main.tf":                "terraform {}",
	}
	for path, contents := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var result, diagnostics bytes.Buffer
	cli := New(&result, &diagnostics, nil)
	if cli.Run([]string{"terraform-roots", "infra", "infra/shared/api", "infra/worker", "infra/modules/standalone", "network"}) != 0 {
		t.Fatal(diagnostics.String())
	}
	var roots []string
	if err := json.Unmarshal(result.Bytes(), &roots); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(root, "infra"), filepath.Join(root, "infra", "modules", "standalone"), filepath.Join(root, "network")}
	if !slices.Equal(roots, want) {
		t.Fatalf("got %v, want %v", roots, want)
	}
}
