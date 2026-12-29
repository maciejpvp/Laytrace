// Package diagram reads authored diagrams independently of deployment inputs.
package diagram

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"laytrace/internal/adapter"
	"laytrace/internal/graph"
)

const MaxBytes = 1 << 20

type Document struct {
	SchemaVersion int        `json:"schemaVersion"`
	Title         string     `json:"title"`
	Source        string     `json:"source,omitempty"`
	Nodes         []Node     `json:"nodes"`
	Connections   []Message  `json:"connections"`
	Workflows     []Workflow `json:"workflows,omitempty"`
}

type Identity struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Node struct {
	Identity
	Icon        *string `json:"icon,omitempty"`
	Description string  `json:"description,omitempty"`
}

type Message struct {
	From        string `json:"from"`
	To          string `json:"to"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

type Workflow struct {
	Identity
	Steps []Step `json:"steps"`
}

type Step struct {
	*Message
	Decision *string   `json:"decision,omitempty"`
	Yes      []Message `json:"yes,omitempty"`
	No       []Message `json:"no,omitempty"`
}

func Read(r io.Reader, icons []string) (*Document, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxBytes {
		return nil, errors.New("diagram exceeds 1 MiB")
	}
	// JSON null would silently clear optional fields and erase malformed branches.
	decoder := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		token, err := decoder.ReadToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if token.Kind() == 'n' {
			return nil, fmt.Errorf("%s: null is not supported", decoder.StackPointer())
		}
	}
	var d Document
	if err := json.Unmarshal(data, &d, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if err := d.validate(icons); err != nil {
		return nil, err
	}
	return &d, nil
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func required(value string, limit int) bool {
	return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= limit
}

func (item Identity) check(path string, seen map[string]bool) error {
	if !idPattern.MatchString(item.ID) {
		return fmt.Errorf("%s.id: use 1–64 letters, digits, hyphens or underscores, starting with a letter or digit", path)
	}
	if seen[item.ID] {
		return fmt.Errorf("%s.id: duplicate ID %q", path, item.ID)
	}
	seen[item.ID] = true
	if !required(item.Name, 48) {
		return fmt.Errorf("%s.name: expected nonblank text up to 48 characters", path)
	}
	return nil
}

func (m Message) check(path string, nodes map[string]bool) error {
	if !nodes[m.From] {
		return fmt.Errorf("%s.from: expected an existing node ID", path)
	}
	if !nodes[m.To] {
		return fmt.Errorf("%s.to: expected an existing node ID", path)
	}
	if !required(m.Label, 96) {
		return fmt.Errorf("%s.label: expected nonblank text up to 96 characters", path)
	}
	if utf8.RuneCountInString(m.Description) > 1000 {
		return fmt.Errorf("%s.description: maximum 1000 characters", path)
	}
	return nil
}

func (d Document) validate(icons []string) error {
	if d.SchemaVersion != 1 {
		return errors.New("schemaVersion: expected 1")
	}
	if !required(d.Title, 100) {
		return errors.New("title: expected nonblank text up to 100 characters")
	}
	if utf8.RuneCountInString(d.Source) > 500 {
		return errors.New("source: maximum 500 characters")
	}
	if len(d.Nodes) < 1 || len(d.Nodes) > 32 {
		return errors.New("nodes: expected 1–32 components")
	}
	ids := map[string]bool{}
	for i, n := range d.Nodes {
		path := fmt.Sprintf("nodes[%d]", i)
		if err := n.check(path, ids); err != nil {
			return err
		}
		if n.Icon != nil && !slices.Contains(icons, *n.Icon) {
			return fmt.Errorf("%s.icon: unsupported icon; use diagram --list-icons", path)
		}
		if utf8.RuneCountInString(n.Description) > 1000 {
			return fmt.Errorf("%s.description: maximum 1000 characters", path)
		}
	}
	if d.Connections == nil || len(d.Connections) > 64 {
		return errors.New("connections: expected an array of up to 64 messages")
	}
	for i, m := range d.Connections {
		if err := m.check(fmt.Sprintf("connections[%d]", i), ids); err != nil {
			return err
		}
	}
	if len(d.Workflows) > 12 {
		return errors.New("workflows: maximum 12 workflows")
	}
	flows := map[string]bool{}
	for i, w := range d.Workflows {
		path := fmt.Sprintf("workflows[%d]", i)
		if err := w.check(path, flows); err != nil {
			return err
		}
		if len(w.Steps) < 1 || len(w.Steps) > 24 {
			return fmt.Errorf("%s.steps: expected 1–24 steps", path)
		}
		for j, s := range w.Steps {
			step := fmt.Sprintf("%s.steps[%d]", path, j)
			if s.Message != nil {
				if s.Decision != nil || s.Yes != nil || s.No != nil {
					return fmt.Errorf("%s: choose either a message or a decision", step)
				}
				if err := s.Message.check(step, ids); err != nil {
					return err
				}
				continue
			}
			if s.Decision == nil || !required(*s.Decision, 96) {
				return fmt.Errorf("%s.decision: expected a question up to 96 characters", step)
			}
			for _, branch := range []struct {
				name     string
				messages []Message
			}{{"yes", s.Yes}, {"no", s.No}} {
				if len(branch.messages) < 1 || len(branch.messages) > 8 {
					return fmt.Errorf("%s.%s: expected 1–8 messages", step, branch.name)
				}
				for k, m := range branch.messages {
					if err := m.check(fmt.Sprintf("%s.%s[%d]", step, branch.name, k), ids); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func (d Document) Graph() (graph.Graph, error) {
	g := adapter.NewGraph()
	for _, n := range d.Nodes {
		node := graph.Node{ID: n.ID, Name: n.Name, Type: "component"}
		if n.Icon != nil && strings.HasPrefix(*n.Icon, "aws:") {
			node.Provider = "aws"
			node.Service = strings.TrimPrefix(*n.Icon, "aws:")
		}
		g.Nodes = append(g.Nodes, node)
	}
	index := make(adapter.EdgeIndex)
	for _, m := range d.Connections {
		index.Add(&g, m.From, m.To, graph.ConnectsTo, "", graph.Evidence{Source: "diagram", Label: m.Label, Details: m.Description})
	}
	err := adapter.FinalizeGraph(&g)
	return g, err
}
