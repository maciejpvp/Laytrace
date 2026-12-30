// Package diagram reads authored diagrams independently of deployment inputs.
package diagram

import (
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
	V2            *Catalog `json:"-"`
	SchemaVersion int      `json:"schemaVersion"`
	Title         string   `json:"title"`
	Source        string   `json:"source,omitempty"`
	View
	Workflows []Workflow `json:"workflows,omitempty"`
}

var changes = map[string]graph.Change{
	"created": graph.Create, "modified": graph.Update, "deleted": graph.Delete,
	"unchanged": graph.Unchanged, "not-modified": graph.Unchanged,
}

type Status struct {
	Change *string `json:"change,omitempty"`
}

func (s Status) checkChange(path string) error {
	if s.Change != nil && changes[*s.Change] == "" {
		return fmt.Errorf("%s.change: expected created, modified, deleted, unchanged or not-modified", path)
	}
	return nil
}

type Identity struct {
	Status
	ID   string `json:"id"`
	Name string `json:"name"`
}

type View struct {
	Nodes       []Node       `json:"nodes"`
	Connections []Connection `json:"connections"`
}

type Node struct {
	Identity
	Contract
	Icon             *string           `json:"icon,omitempty"`
	Responsibilities []string          `json:"responsibilities,omitempty"`
	Configuration    map[string]string `json:"configuration,omitempty"`
	Functions        []Function        `json:"functions,omitempty"`
	Endpoints        []Endpoint        `json:"endpoints,omitempty"`
	Internals        *View             `json:"internals,omitempty"`
}

type Endpoint struct {
	Status
	Details
}

type Message struct {
	Status
	From        string   `json:"from"`
	To          string   `json:"to"`
	Label       string   `json:"label"`
	Description string   `json:"description,omitempty"`
	Details     *Details `json:"details,omitempty"`
}

type Connection struct {
	Message
	ID *string `json:"id,omitempty"`
}

type Call struct {
	*Message
	Operation *string `json:"operation,omitempty"`
	Condition *string `json:"condition,omitempty"`
}

type Workflow struct {
	Identity
	Steps []Step `json:"steps"`
}

type Step struct {
	Call
	Decision *string `json:"decision,omitempty"`
	Yes      []Call  `json:"yes,omitempty"`
	No       []Call  `json:"no,omitempty"`
}

func Read(r io.Reader, icons []string) (*Document, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxBytes {
		return nil, errors.New("diagram exceeds 1 MiB")
	}
	change, err := inspectJSON(data)
	if err != nil {
		return nil, err
	}
	var header struct {
		Version int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, errors.New("schemaVersion: invalid json or data after document")
	}
	if header.Version == 2 {
		var c Catalog
		if err := json.Unmarshal(data, &c, json.RejectUnknownMembers(true)); err != nil {
			return nil, decodeError(err)
		}
		if change != "" && (c.Comparison == nil || c.Comparison.Base == "") {
			return nil, fmt.Errorf("%s: change requires a comparison baseline", change)
		}
		return c.document(icons)
	}
	var d Document
	if err := json.Unmarshal(data, &d, json.RejectUnknownMembers(true)); err != nil {
		return nil, decodeError(err)
	}
	if err := d.validate(icons); err != nil {
		return nil, err
	}
	return &d, nil
}

func decodeError(err error) error {
	var semantic *json.SemanticError
	if errors.As(err, &semantic) {
		return fmt.Errorf("%s: unknown field or invalid json value", semantic.JSONPointer)
	}
	return errors.New("invalid json document")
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
		return fmt.Errorf("%s.id: duplicate ID", path)
	}
	seen[item.ID] = true
	if !required(item.Name, 48) {
		return fmt.Errorf("%s.name: expected nonblank text up to 48 characters", path)
	}
	return item.checkChange(path)
}

type references struct {
	functions  map[string]map[string]bool
	operations map[string]bool
}

func (c Call) check(path string, refs references) error {
	if c.Condition != nil && !required(*c.Condition, 500) {
		return fmt.Errorf("%s.condition: expected text up to 500 characters", path)
	}
	if c.Operation == nil {
		return c.Message.check(path, refs)
	}
	if c.Message != nil || !refs.operations[*c.Operation] {
		return fmt.Errorf("%s.operation: expected an existing connection ID without inline message fields", path)
	}
	return nil
}

func (m *Message) check(path string, refs references) error {
	if m == nil {
		return fmt.Errorf("%s: expected a message", path)
	}
	if refs.functions[m.From] == nil {
		return fmt.Errorf("%s.from: expected an existing node ID", path)
	}
	if refs.functions[m.To] == nil {
		return fmt.Errorf("%s.to: expected an existing node ID", path)
	}
	if !required(m.Label, 96) {
		return fmt.Errorf("%s.label: expected nonblank text up to 96 characters", path)
	}
	if m.Details != nil {
		if err := m.Details.validate(path+".details", refs.functions[m.To]); err != nil {
			return err
		}
	}
	if utf8.RuneCountInString(m.Description) > 1000 {
		return fmt.Errorf("%s.description: maximum 1000 characters", path)
	}
	return m.checkChange(path)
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
	refs := newReferences()
	if err := d.View.validate("", icons, refs, 0); err != nil {
		return err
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
			if s.Message != nil || s.Operation != nil || s.Condition != nil {
				if s.Decision != nil || s.Yes != nil || s.No != nil {
					return fmt.Errorf("%s: choose either a message or a decision", step)
				}
				if err := s.Call.check(step, refs); err != nil {
					return err
				}
				continue
			}
			if s.Decision == nil || !required(*s.Decision, 96) {
				return fmt.Errorf("%s.decision: expected a question up to 96 characters", step)
			}
			for _, branch := range []struct {
				name     string
				messages []Call
			}{{"yes", s.Yes}, {"no", s.No}} {
				if len(branch.messages) < 1 || len(branch.messages) > 8 {
					return fmt.Errorf("%s.%s: expected 1–8 messages", step, branch.name)
				}
				for k, m := range branch.messages {
					if err := m.check(fmt.Sprintf("%s.%s[%d]", step, branch.name, k), refs); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func newReferences() references {
	return references{map[string]map[string]bool{}, map[string]bool{}}
}

func (v View) validate(prefix string, icons []string, refs references, depth int) error {
	if depth > 4 {
		return fmt.Errorf("%s: maximum 4 levels of internals", strings.TrimSuffix(prefix, "."))
	}
	if len(v.Nodes) < 1 || depth >= 0 && len(v.Nodes) > 32 {
		return fmt.Errorf("%snodes: expected 1–32 components", prefix)
	}
	ids := map[string]bool{}
	for i, n := range v.Nodes {
		path := fmt.Sprintf("%snodes[%d]", prefix, i)
		if err := n.check(path, ids); err != nil {
			return err
		}
		if n.Icon != nil && !slices.Contains(icons, *n.Icon) {
			return fmt.Errorf("%s.icon: unsupported icon; use diagram --list-icons", path)
		}
		refs.functions[n.ID] = map[string]bool{}
		if err := n.validate(path, refs.functions[n.ID]); err != nil {
			return err
		}
		if n.Internals != nil {
			if err := n.Internals.validate(path+".internals.", icons, newReferences(), max(depth, 0)+1); err != nil {
				return err
			}
		}
	}
	if v.Connections == nil || depth >= 0 && len(v.Connections) > 64 {
		return fmt.Errorf("%sconnections: expected an array of up to 64 messages", prefix)
	}
	for i, m := range v.Connections {
		path := fmt.Sprintf("%sconnections[%d]", prefix, i)
		if m.ID != nil {
			if !idPattern.MatchString(*m.ID) || refs.operations[*m.ID] {
				return fmt.Errorf("%s.id: invalid or duplicate operation ID", path)
			}
			refs.operations[*m.ID] = true
		}
		if err := m.check(path, refs); err != nil {
			return err
		}
	}
	return nil
}

func (d Document) Graph() (graph.Graph, error) {
	g := adapter.NewGraph()
	for _, n := range d.Nodes {
		node := graph.Node{ID: n.ID, Name: n.Name, Type: "component"}
		if n.Change != nil {
			node.Change = changes[*n.Change]
		}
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

func (d Document) Selectors() []string {
	var result []string
	if d.V2 == nil {
		result = append(result, "view:overview")
	} else {
		for _, v := range d.V2.Views {
			result = append(result, "view:"+v.ID)
			for _, g := range v.Groups {
				result = append(result, "group:"+v.ID+"/"+g.ID)
			}
		}
	}
	for _, w := range d.Workflows {
		if !deleted(w.Change) || d.V2 == nil {
			result = append(result, "workflow:"+w.ID)
		}
	}
	var walk func(string, View)
	walk = func(prefix string, v View) {
		for _, n := range v.Nodes {
			if n.Internals != nil {
				result = append(result, prefix+n.ID)
				walk(prefix+n.ID+"/", *n.Internals)
			}
		}
	}
	walk("component:", d.View)
	return result
}
