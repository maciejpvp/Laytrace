package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestKnowledgePreference(t *testing.T) {
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, t.TempDir())
	}
	root := t.TempDir()
	if err := exec.Command("git", "init", "-q", root).Run(); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	run := func(code int, want string, args ...string) {
		t.Helper()
		var out, logs bytes.Buffer
		cli := newTestCLI(&out, &logs, nil)
		if got := cli.Run(append([]string{"knowledge"}, args...)); got != code || !bytes.Contains(out.Bytes(), []byte(want)) {
			t.Fatalf("%v: %d %q %q", args, got, out.String(), logs.String())
		}
	}
	run(0, "unknown", "status")
	run(1, "", "consent")
	run(0, "declined", "consent", "--decision", "no", "--root", root)
	run(0, "declined", "status")
	base := filepath.Join(root, ".laytrace")
	if _, err := os.Stat(base); !os.IsNotExist(err) {
		t.Fatal("refusal wrote to repository")
	}
	if err := os.Mkdir(base, 0700); err != nil {
		t.Fatal(err)
	}
	ignore := filepath.Join(base, ".gitignore")
	if err := os.WriteFile(ignore, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	run(0, "enabled", "consent", "--decision", "yes")
	run(0, "enabled", "status", "--root", root)
	run(0, "unknown", "status", "--root", t.TempDir())
	run(0, "declined", "consent", "--decision", "no")
	if b, err := os.ReadFile(ignore); err != nil || string(b) != "existing\n/local/\n" {
		t.Fatalf("gitignore: %q, %v", b, err)
	}
	other := t.TempDir()
	if os.Symlink(base, filepath.Join(other, ".laytrace")) == nil {
		run(1, "", "consent", "--decision", "yes", "--root", other)
		run(0, "unknown", "status", "--root", other)
	}
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, "")
	}
	run(1, "", "status")
}

func TestKnowledgeCLI(t *testing.T) {
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, t.TempDir())
	}
	root := t.TempDir()
	invoke := func(code int, args ...string) map[string]any {
		t.Helper()
		var out, logs bytes.Buffer
		cli := newTestCLI(&out, &logs, nil)
		if got := cli.Run(append(append([]string{"knowledge"}, args...), "--root", root)); got != code {
			t.Fatalf("%v: %d %q %q", args, got, out.String(), logs.String())
		}
		var data map[string]any
		if code == 0 && json.Unmarshal(out.Bytes(), &data) != nil {
			t.Fatalf("expected JSON, got %q", out.String())
		}
		return data
	}
	invoke(1, "check")
	invoke(0, "consent", "--decision", "yes")
	inventory := invoke(0, "check")["revision"].(string)
	candidate := filepath.Join(root, ".laytrace", "local", "candidate.json")
	definition := `{"schemaVersion":2,"title":"Project","nodes":[{"id":"api","name":"API"}],"connections":[],"views":[{"id":"app","name":"App","kind":"application","nodes":["api"],"connections":[]}],"workflows":[],"defaultView":"view:app"}`
	if err := os.WriteFile(candidate, []byte(definition), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(1, "publish", "--candidate", candidate, "--revision", inventory)
	revision := invoke(0, "check", "--candidate", candidate)["revision"].(string)
	changed := bytes.Replace([]byte(definition), []byte("Project"), []byte("Updated"), 1)
	if err := os.WriteFile(candidate, changed, 0600); err != nil {
		t.Fatal(err)
	}
	invoke(1, "publish", "--candidate", candidate, "--revision", revision)
	if _, err := os.Stat(filepath.Join(root, ".laytrace", "architecture.json")); !os.IsNotExist(err) {
		t.Fatal("published an unreviewed candidate")
	}
	revision = invoke(0, "check", "--candidate", candidate)["revision"].(string)
	invoke(0, "publish", "--candidate", candidate, "--revision", revision)
	invoke(1, "publish", "--candidate", candidate, "--revision", revision)
	if got := invoke(0, "check"); len(got["reused"].([]any)) != 2 {
		t.Fatal(got)
	}
	invoke(0, "consent", "--decision", "no")
	invoke(1, "check")
}
