package knowledge

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"laytrace/internal/diagram"
	"laytrace/internal/render"
)

const (
	shared   = "architecture.json"
	cache    = "local/manifest.json"
	maxCache = 32 << 20
)

type Review struct {
	Revision string   `json:"revision"`
	Changed  []string `json:"changed"`
	Affected []string `json:"affected"`
	Reused   []string `json:"reused"`
	Reason   string   `json:"reason,omitempty"`
}

type manifest struct {
	Version                  int
	Branch, Head, Definition string
	Files                    map[string]string
	// Each fingerprint is the last generated value, before manual overrides.
	Fields   map[string]map[string]string
	Checksum string
}

type snapshot struct {
	Review
	old, current   manifest
	raw, candidate []byte
	deleted        bool
}

func hashJSON(v any) string {
	b, _ := json.Marshal(v)
	return digest(b)
}

func loadCache(data []byte) manifest {
	var m manifest
	if json.Unmarshal(data, &m) != nil || m.Version != 1 || m.Files == nil || m.Fields == nil {
		return manifest{}
	}
	check := m.Checksum
	m.Checksum = ""
	if check != hashJSON(m) {
		return manifest{}
	}
	return m
}

type dependencies struct {
	owners map[string][]string
	users  map[string][]string
}

func index(c *diagram.Catalog) dependencies {
	d := dependencies{map[string][]string{}, map[string][]string{}}
	add := func(id string, refs []string, evidence []diagram.EvidenceItem) {
		if _, ok := d.users[id]; !ok {
			d.users[id] = nil
		}
		for _, ref := range refs {
			d.users[ref] = append(d.users[ref], id)
		}
		for _, e := range evidence {
			d.owners[e.File] = append(d.owners[e.File], id)
		}
	}
	if c == nil {
		return d
	}
	for _, n := range c.Nodes {
		add("node:"+n.ID, n.DependsOn, n.Evidence)
	}
	for _, op := range c.Connections {
		id := "connection:" + *op.ID
		add(id, op.DependsOn, op.Evidence)
		// Contract and routing dependencies affect both endpoints just like direct evidence.
		for _, endpoint := range []string{"node:" + op.From, "node:" + op.To} {
			add(endpoint, op.DependsOn, op.Evidence)
		}
		add(id, []string{"node:" + op.From, "node:" + op.To}, nil)
	}
	for _, v := range c.Views {
		id := "view:" + v.ID
		add(id, v.DependsOn, v.Evidence)
		for _, n := range v.Nodes {
			add(id, []string{"node:" + n}, nil)
		}
		for _, op := range v.Connections {
			add(id, []string{"connection:" + op}, nil)
		}
	}
	for _, w := range c.Workflows {
		id := "workflow:" + w.ID
		add(id, w.DependsOn, w.Evidence)
		for _, v := range w.Vertices {
			var refs []string
			if v.Operation != nil {
				refs = append(refs, "connection:"+*v.Operation)
			}
			if v.Component != "" {
				refs = append(refs, "node:"+v.Component)
			}
			if v.Message != nil {
				refs = append(refs, "node:"+v.Message.From, "node:"+v.Message.To)
			}
			add(id, refs, v.Evidence)
		}
		for _, t := range w.Transitions {
			add(id, nil, t.Evidence)
		}
	}
	return d
}

func (s *snapshot) impact(d dependencies) {
	s.Changed, s.Affected, s.Reused = []string{}, []string{}, []string{}
	paths := maps.Clone(s.current.Files)
	maps.Copy(paths, s.old.Files)
	var queue []string
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		if s.current.Files[path] == s.old.Files[path] {
			continue
		}
		s.Changed = append(s.Changed, path)
		if len(d.owners[path]) == 0 && s.Reason == "" {
			s.Reason = "unmapped-change"
		}
		queue = append(queue, d.owners[path]...)
	}
	affected := map[string]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if affected[id] {
			continue
		}
		affected[id] = true
		queue = append(queue, d.users[id]...)
	}
	for _, id := range slices.Sorted(maps.Keys(d.users)) {
		if affected[id] || s.Reason != "" {
			s.Affected = append(s.Affected, id)
		} else {
			s.Reused = append(s.Reused, id)
		}
	}
}

// Only source fingerprints are retained. The Git index is part of each path's fingerprint.
func (p *Project) inventory(known map[string][]string) (manifest, error) {
	m := manifest{Version: 1, Files: map[string]string{}}
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return m, err
	}
	defer root.Close()
	const maxFiles = 100000
	paths := map[string]string{}
	if p.git {
		branch, _ := p.runGit("symbolic-ref", "-q", "HEAD")
		head, err := p.runGit("rev-parse", "--verify", "HEAD")
		if err != nil && len(branch) == 0 {
			return m, err
		}
		m.Branch, m.Head = digest(branch), digest(head)
		for _, mode := range []string{"--stage", "--others"} {
			data, err := p.runGit("ls-files", "-z", mode, "--exclude-standard")
			if err != nil {
				return m, err
			}
			for entry := range strings.SplitSeq(string(data), "\x00") {
				if entry == "" {
					continue
				}
				path, stage := entry, ""
				if mode == "--stage" {
					stage, path, _ = strings.Cut(entry, "\t")
				}
				if eligible(path) {
					paths[path] += stage
				}
				if len(paths) > maxFiles {
					return m, errors.New("inventory limit exceeded")
				}
			}
		}
	} else {
		err := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !eligible(path) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !d.IsDir() {
				paths[path] = ""
			}
			if len(paths) > maxFiles {
				return errors.New("inventory limit exceeded")
			}
			return nil
		})
		if err != nil {
			return m, err
		}
	}
	for path := range known {
		if !eligible(path) {
			return m, errors.New("excluded evidence")
		}
		if _, ok := paths[path]; !ok {
			paths[path] = ""
		}
	}
	for path, stage := range paths {
		encoded, _ := json.Marshal(path)
		if !utf8.ValidString(path) || !fs.ValidPath(path) || diagram.Safe(encoded) != nil {
			return m, errors.New("invalid evidence path")
		}
		st, err := root.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			if stage != "" {
				m.Files[path] = "missing:" + digest([]byte(stage))
			}
			continue
		}
		if err != nil || !st.Mode().IsRegular() {
			return m, errors.New("unavailable evidence")
		}
		f, err := root.Open(path)
		if err != nil {
			return m, err
		}
		h := sha256.New()
		if _, declared := known[path]; !declared && strings.HasSuffix(path, ".html") {
			var header [1024]byte
			n, _ := f.ReadAt(header[:], 0)
			if bytes.Contains(header[:n], []byte("<title>Laytrace · ")) {
				f.Close()
				continue
			}
		}
		n, err := io.Copy(h, io.LimitReader(f, 64<<20+1))
		f.Close()
		if err != nil || n != st.Size() || n > 64<<20 {
			return m, errors.New("unreadable evidence")
		}
		m.Files[path] = fmt.Sprintf("%x:%s", h.Sum(nil), stage)
	}
	return m, nil
}

func eligible(path string) bool {
	for part := range strings.SplitSeq(strings.ToLower(path), "/") {
		switch part {
		case ".git", ".laytrace", "node_modules", "vendor", "__pycache__", ".venv", "dist", "target", ".aws", ".ssh", "credentials", "id_rsa", "id_ed25519":
			return false
		}
		if strings.HasPrefix(part, ".env") || strings.Contains(part, ".secret") {
			return false
		}
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".key", ".pem", ".p12", ".png", ".jpg", ".woff2", ".zip", ".pdf", ".exe", ".pyc":
		return false
	}
	return true
}

func catalog(data []byte) (*diagram.Catalog, error) {
	doc, err := diagram.Read(bytes.NewReader(data), render.DiagramIcons())
	if err != nil || doc.V2 == nil {
		return nil, errors.New("expected a safe, valid v2 architecture")
	}
	return doc.V2, nil
}

// A branch with no definition history can start fresh. Keep staged and local deletions protected.
func (p *Project) neverTrackedDefinition(head string) bool {
	const path = ".laytrace/" + shared
	index, err := p.runGit("ls-files", "-z", "--", path)
	if err != nil || len(index) != 0 {
		return false
	}
	if head == digest(nil) { // A new repository has an index but no commits.
		return true
	}
	history, err := p.runGit("rev-list", "-1", "HEAD", "--", path)
	return err == nil && len(history) == 0
}

func (p *Project) scan(dir *os.Root, path string) (snapshot, error) {
	var s snapshot
	var err error
	var candidate *diagram.Catalog
	if path != "" {
		s.candidate, err = read(path, diagram.MaxBytes)
		if err != nil {
			return s, errors.New("cannot read knowledge candidate")
		}
		candidate, err = catalog(s.candidate)
		if err != nil {
			return s, err
		}
	}
	s.raw, err = read(filepath.Join(dir.Name(), shared), diagram.MaxBytes)
	var c *diagram.Catalog
	if err == nil {
		c, err = catalog(s.raw)
		if err != nil {
			return s, errors.New("invalid shared architecture preserved; review manually")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return s, errors.New("cannot read shared architecture")
	}
	data, _ := read(filepath.Join(dir.Name(), cache), maxCache)
	s.old = loadCache(data)
	d := index(c)
	// Newly referenced, ignored files must enter the reviewed revision before publication.
	for path := range index(candidate).owners {
		if _, known := d.owners[path]; !known {
			d.owners[path] = nil
		}
	}
	s.current, err = p.inventory(d.owners)
	s.current.Definition = digest(s.raw)
	switch {
	case err != nil:
		s.Reason = "incomplete-inventory"
	case c == nil:
		s.Reason = "missing-definition"
		s.deleted = s.old.Version != 0 && (!p.git || s.old.Branch == "" || s.old.Branch == s.current.Branch)
		if !s.deleted && p.git {
			s.deleted = !p.neverTrackedDefinition(s.current.Head)
		}
		if !s.deleted {
			s.old = manifest{}
		}
	case s.old.Version == 0:
		s.Reason = "missing-or-invalid-cache"
	case s.old.Definition != s.current.Definition:
		s.Reason = "definition-changed"
	case s.old.Branch != s.current.Branch || (s.old.Head != s.current.Head && maps.Equal(s.old.Files, s.current.Files)):
		s.Reason = "revision-changed"
	}
	s.impact(d)
	if encoded, _ := json.Marshal(s.Changed); diagram.Safe(encoded) != nil {
		return snapshot{}, errors.New("unsafe evidence paths")
	}
	if err == nil {
		s.Revision = hashJSON([]any{s.current, s.deleted, digest(data), digest(s.candidate)})
	}
	return s, nil
}

func (p *Project) Check(path string) (Review, error) {
	dir, err := p.storage(false)
	if err != nil {
		return Review{}, err
	}
	defer dir.Close()
	s, err := p.scan(dir, path)
	return s.Review, err
}
