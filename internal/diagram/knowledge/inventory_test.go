package knowledge

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sample = `{
 "schemaVersion":2,"title":"Test","defaultView":"view:app",
 "nodes":[
 {"id":"a","name":"API","evidence":[{"file":"api.go","basis":"observed"}],"dependsOn":["connection:publish"]},
 {"id":"b","name":"Consumer","evidence":[{"file":"consumer.go","basis":"observed"}],"dependsOn":["connection:publish"]},
 {"id":"c","name":"Isolated","evidence":[{"file":"isolated.go","basis":"observed"}]}],
 "connections":[{"id":"publish","from":"a","to":"b","kind":"event","label":"Item","evidence":[{"file":"event.proto","basis":"observed"}]}],
 "views":[{"id":"app","kind":"application","name":"Application","nodes":["a","b","c"],"connections":["publish"]}],
 "workflows":[{"id":"process","name":"Order","vertices":[{"id":"start","kind":"start"},{"id":"send","kind":"interaction","operation":"publish"},{"id":"end","kind":"end"}],"transitions":[{"id":"first","from":"start","to":"send"},{"id":"second","from":"send","to":"end"}]}]
}`

func write(t *testing.T, root, path, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}
func git(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %v %s", args, err, out)
	}
}
func project(t *testing.T, withGit bool) *Project {
	t.Helper()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, t.TempDir())
	}
	root := t.TempDir()
	if withGit {
		git(t, root, "init", "-q")
	}
	p, err := Status(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Consent("yes"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"api.go", "consumer.go", "isolated.go", "event.proto"} {
		write(t, root, f, "abc")
	}
	return p
}
func check(t *testing.T, p *Project, path string) Review {
	t.Helper()
	r, err := p.Check(path)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSettingsOutsideProject(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "config")
	if err := os.Symlink(root, link); err != nil {
		t.Skip(err)
	}
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(key, link)
	}
	if _, err := Status(root); err == nil {
		t.Fatal("repository could supply its own consent")
	}
}

func TestMissingIgnoreAfterBranchSwitch(t *testing.T) {
	p := project(t, true)
	ignore := filepath.Join(p.root, ".laytrace", ".gitignore")
	git(t, p.root, "add", "api.go")
	git(t, p.root, "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-qm", "base")
	git(t, p.root, "switch", "-qc", "knowledge")
	git(t, p.root, "add", ".laytrace/.gitignore")
	git(t, p.root, "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-qm", "ignore")
	git(t, p.root, "switch", "-q", "--detach", "HEAD~")
	if _, err := os.Stat(ignore); !os.IsNotExist(err) {
		t.Fatal("expected ignore file to be absent on the base commit")
	}
	git(t, p.root, "check-ignore", "-q", "--", ".laytrace/local/candidate.json")
	if r := check(t, p, ""); r.Revision == "" {
		t.Fatal(r)
	}
	git(t, p.root, "switch", "-q", "knowledge")
}

func TestIndirectContractChange(t *testing.T) {
	// Only the operation references the contract. Both its endpoints depend on it.
	doc := strings.ReplaceAll(sample, `,"dependsOn":["connection:publish"]`, "")
	doc = strings.Replace(doc, `"kind":"event"`, `"kind":"event","dependsOn":["node:c"]`, 1)
	c, err := catalog([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	s := snapshot{current: manifest{Files: map[string]string{"isolated.go": "changed"}}}
	s.impact(index(c))
	if len(s.Affected) != 6 || len(s.Reused) != 0 {
		t.Fatal(s.Review)
	}
}

func TestCorruptCache(t *testing.T) {
	p := project(t, false)
	write(t, p.root, ".laytrace/"+shared, sample)
	for _, invalid := range []string{"null", `{"Version":1,"Files":`, `{"Version":1,"Files":{},"Fields":{},"Checksum":"wrong"}`} {
		write(t, p.root, ".laytrace/"+cache, invalid)
		if r := check(t, p, ""); r.Reason != "missing-or-invalid-cache" || len(r.Reused) != 0 || len(r.Affected) != 6 {
			t.Fatal(r)
		}
	}
	// Even a self-consistent cache is untrusted when inventory fails.
	m := manifest{Version: 1, Files: map[string]string{"password=CANARY": "hash"}, Fields: map[string]map[string]string{}}
	m.Checksum = hashJSON(m)
	data, _ := json.Marshal(m)
	write(t, p.root, ".laytrace/"+cache, string(data))
	write(t, p.root, "token=CANARY", "")
	if r, err := p.Check(""); err == nil || strings.Contains(err.Error(), "CANARY") || len(r.Changed) != 0 {
		t.Fatal("exposed unsafe cached path")
	}
}

func TestInventory(t *testing.T) {
	for _, gitRepo := range []bool{false, true} {
		p := project(t, gitRepo)
		write(t, p.root, ".laytrace/"+shared, sample)
		if gitRepo {
			git(t, p.root, "add", "api.go")
			git(t, p.root, "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-qm", "fixture")
		}
		if got := check(t, p, ""); got.Reason != "missing-or-invalid-cache" || len(got.Affected) != 6 {
			t.Fatal(got)
		}
		m, err := p.inventory(nil)
		if err != nil {
			t.Fatal(err)
		}
		m.Fields = map[string]map[string]string{}
		m.Definition = digest([]byte(sample))
		m.Checksum = hashJSON(m)
		data, _ := json.Marshal(m)
		write(t, p.root, ".laytrace/"+cache, string(data))
		write(t, p.root, ".env", "VALUE_CANARY")
		write(t, p.root, "report.png", "ignore")
		if got := check(t, p, ""); got.Reason != "" || len(got.Reused) != 6 {
			t.Fatal(got)
		}
		path := filepath.Join(p.root, "isolated.go")
		st, _ := os.Stat(path)
		write(t, p.root, "isolated.go", "xyz")
		if err := os.Chtimes(path, st.ModTime(), st.ModTime()); err != nil {
			t.Fatal(err)
		}
		if got := check(t, p, ""); !slices.Equal(got.Affected, []string{"node:c", "view:app"}) || len(got.Reused) != 4 {
			t.Fatal(got)
		}
		write(t, p.root, "isolated.go", "abc")
		write(t, p.root, "event.proto", "def")
		if got := check(t, p, ""); !slices.Equal(got.Reused, []string{"node:c"}) || len(got.Affected) != 5 {
			t.Fatal(got)
		}
		write(t, p.root, "event.proto", "abc")
		if gitRepo {
			write(t, p.root, "api.go", "staged")
			git(t, p.root, "add", "api.go")
			write(t, p.root, "api.go", "abc")
			if got := check(t, p, ""); !slices.Equal(got.Changed, []string{"api.go"}) {
				t.Fatal(got)
			}
			git(t, p.root, "switch", "-qc", "branch")
			if got := check(t, p, ""); got.Reason != "revision-changed" {
				t.Fatal(got)
			}
		}
		if err := os.Rename(path, path+".new"); err != nil {
			t.Fatal(err)
		}
		if got := check(t, p, ""); len(got.Reused) != 0 || !slices.Contains(got.Changed, "isolated.go.new") || !slices.Contains(got.Changed, "isolated.go") {
			t.Fatal(got)
		}
		write(t, p.root, ".laytrace/"+cache, `{"Version":1}`)
		if got := check(t, p, ""); got.Reason != "missing-or-invalid-cache" {
			t.Fatal(got)
		}
		if os.Symlink(path+".new", path) == nil {
			if got := check(t, p, ""); got.Reason != "incomplete-inventory" || got.Revision != "" {
				t.Fatal(got)
			}
		}
	}
}
