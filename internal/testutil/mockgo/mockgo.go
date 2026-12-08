// Package mockgo supplies a native Go command fixture for simulation tests.
package mockgo

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

//go:embed testdata/main.go
var source []byte

func Install(t *testing.T, mode string) {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	if err := os.WriteFile(src, source, 0600); err != nil {
		t.Fatal(err)
	}
	name := "go"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(dir, name), src)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build mock Go command: %v\n%s", err, output)
	}
	t.Setenv("PATH", dir)
	t.Setenv("MOCK_GO_MODE", mode)
}
