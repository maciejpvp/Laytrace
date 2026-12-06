package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestTerraformRoots(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	files := map[string]string{
		"infra/main.tf": "module \"api\" { source = var.api_path }",
		"infra/variables.tf": `variable "api_path" {
  type = string
  const = true
  default = "./modules/standalone"
}`,
		"infra/shared/api/main.tf.json":  `{"module":{"worker":{"source":"../../worker"}}}`,
		"infra/worker/main.tf":           "module \"external\" { source = \"org/example/aws\" }",
		"infra/modules/standalone/tf.tf": "terraform {}",
		"infra/override.tf":              `variable "api_path" { default = "./shared/api" }`,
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

func TestTerraformRootsFollowsConfigurationSymlink(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	for _, directory := range []string{"root", "child"} {
		if err := os.Mkdir(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile("modules.hcl", []byte(`module "child" { source = "../child" }`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "modules.hcl"), filepath.Join("root", "main.tf")); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlinks are unavailable: %v", err)
		}
		t.Fatal(err)
	}
	var result, diagnostics bytes.Buffer
	if New(&result, &diagnostics, nil).Run([]string{"terraform-roots", "root", "child"}) != 0 {
		t.Fatal(diagnostics.String())
	}
	var roots []string
	if err := json.Unmarshal(result.Bytes(), &roots); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(dir, "root"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(roots, []string{want}) {
		t.Fatalf("got %v, want [%s]", roots, want)
	}
}
