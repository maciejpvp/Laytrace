// Package knowledge manages explicitly enabled, checkout-local diagram knowledge.
package knowledge

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Project struct {
	root, settings string
	git            bool
	Preference     string `json:"preference"`
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func Status(dir string) (*Project, error) {
	config, err := os.UserConfigDir()
	if err != nil || !filepath.IsAbs(config) {
		return nil, errors.New("local settings unavailable")
	}
	if dir == "" {
		dir = "."
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, errors.New("invalid project root")
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return nil, errors.New("expected project directory")
	}
	p := &Project{root: dir, Preference: "unknown"}
	for d := dir; ; d = filepath.Dir(d) {
		if info, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			if !info.IsDir() && !info.Mode().IsRegular() {
				return nil, errors.New("unsafe Git directory")
			}
			p.root, p.git = d, true
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	// A settings parent may be a symlink, even before the settings directory exists.
	for parent := config; ; parent = filepath.Dir(parent) {
		resolved, err := filepath.EvalSymlinks(parent)
		if err == nil {
			rest, err := filepath.Rel(parent, config)
			if err != nil {
				return nil, errors.New("invalid local settings path")
			}
			config = filepath.Join(resolved, rest)
			break
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(parent) == parent {
			return nil, errors.New("local settings unavailable")
		}
	}
	base := filepath.Join(config, "laytrace")
	if rel, err := filepath.Rel(p.root, base); err == nil && filepath.IsLocal(rel) {
		return nil, errors.New("knowledge settings must be outside the project")
	}
	p.settings = filepath.Join(base, "knowledge-v1-"+digest([]byte(p.root)))
	if info, err := os.Lstat(base); errors.Is(err, os.ErrNotExist) {
		return p, nil
	} else if err != nil || !info.IsDir() {
		return nil, errors.New("unsafe local settings directory")
	}
	pref, err := read(p.settings, 16)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil || (string(pref) != "enabled" && string(pref) != "declined") {
		return nil, errors.New("cannot verify knowledge preference")
	}
	p.Preference = string(pref)
	return p, nil
}

func (p *Project) Consent(decision string) error {
	var value string
	switch decision {
	case "yes":
		value = "enabled"
	case "no":
		value = "declined"
	default:
		return errors.New("expected --decision yes or no")
	}
	dir := filepath.Dir(p.settings)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return errors.New("cannot save knowledge preference")
	}
	config, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer config.Close()
	if value == "enabled" {
		data, err := p.storage(true)
		if err != nil {
			return err
		}
		data.Close()
	}
	if err := replace(config, filepath.Base(p.settings), []byte(value)); err != nil {
		return err
	}
	p.Preference = value
	return nil
}

func read(path string, max int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > max {
		return nil, errors.New("unsafe or oversized file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("file changed while opening")
	}
	b, err := io.ReadAll(io.LimitReader(file, max+1))
	if int64(len(b)) > max {
		return nil, errors.New("oversized file")
	}
	return b, err
}

// Keep temporary files and both sides of rename confined to the opened directory.
func replace(dir *os.Root, name string, b []byte) error {
	if info, err := dir.Lstat(name); !errors.Is(err, os.ErrNotExist) && (err != nil || !info.Mode().IsRegular()) {
		return errors.New("unsafe knowledge destination")
	}
	tmp := filepath.Join(filepath.Dir(name), ".laytrace-"+rand.Text())
	f, err := dir.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errors.New("failed to write knowledge")
	}
	return dir.Rename(tmp, name)
}

func (p *Project) runGit(args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.fsmonitor=false", "-c", "core.hooksPath="}, args...)...)
	cmd.Dir = p.root
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0")
	return cmd.Output()
}

func (p *Project) storage(init bool) (*os.Root, error) {
	if !init && p.Preference != "enabled" {
		return nil, errors.New("knowledge requires explicit consent")
	}
	project, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	const base = ".laytrace"
	if err := project.Mkdir(base, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	if st, err := project.Lstat(base); err != nil || !st.IsDir() {
		return nil, errors.New("unsafe or absent .laytrace directory")
	}
	dir, err := project.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	if err := p.local(dir, init); err != nil {
		dir.Close()
		return nil, err
	}
	return dir, nil
}

func (p *Project) local(dir *os.Root, init bool) error {
	if init {
		b, err := read(filepath.Join(dir.Name(), ".gitignore"), 1<<20)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if !bytes.HasSuffix(append([]byte("\n"), bytes.TrimRight(b, "\r\n")...), []byte("\n/local/")) {
			if len(b) > 0 && !bytes.HasSuffix(b, []byte("\n")) {
				b = append(b, '\n')
			}
			if err := replace(dir, ".gitignore", append(b, "/local/\n"...)); err != nil {
				return err
			}
		}
	}
	if p.git {
		tracked, err := p.runGit("ls-files", "-z", "--", ".laytrace/local")
		if err != nil || len(tracked) > 0 {
			return errors.New("cannot verify untracked local knowledge")
		}
	}
	if err := dir.Mkdir("local", 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if st, err := dir.Lstat("local"); err != nil || !st.IsDir() {
		return errors.New("unsafe or absent local knowledge directory")
	}
	if p.git {
		// A branch switch can remove the shared rule while leaving the local cache.
		const rule = "local/.gitignore"
		b, err := read(filepath.Join(dir.Name(), rule), 1<<20)
		if errors.Is(err, os.ErrNotExist) {
			b = []byte("*\n")
			err = replace(dir, rule, b)
		}
		if err != nil {
			return errors.New("cannot protect local knowledge")
		}
		path := ".laytrace/local/"
		if string(b) == "*\n" {
			path += "manifest.json"
		}
		if _, err := p.runGit("check-ignore", "-q", "--", path); err != nil {
			return errors.New("local knowledge must be ignored")
		}
	}
	return nil
}
