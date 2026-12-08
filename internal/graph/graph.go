// Package graph defines the source-independent model consumed by renderers.
package graph

import (
	"cmp"
	"errors"
	"slices"
)

type Change string

const (
	Unchanged Change = "unchanged"
	Create    Change = "create"
	Update    Change = "update"
	Delete    Change = "delete"
	Replace   Change = "replace"
)

type ReplacementOrder string

const (
	DeleteBeforeCreate ReplacementOrder = "delete-before-create"
	CreateBeforeDelete ReplacementOrder = "create-before-delete"
)

type ReplacementReason string

const (
	ReplacementTainted   ReplacementReason = "tainted"
	ReplacementRequested ReplacementReason = "requested"
	ReplacementTriggered ReplacementReason = "triggered"
)

type Kind string

const (
	Contains   Kind = "contains"
	DependsOn  Kind = "depends_on"
	ConnectsTo Kind = "connects_to"
	Triggers   Kind = "triggers"
)

type Graph struct {
	SchemaVersion    int    `json:"schemaVersion"`
	Simulated        bool   `json:"simulated,omitempty"`
	PreviewProvider  string `json:"previewProvider,omitempty"`
	CDKDiffMethod    string `json:"cdkDiffMethod,omitempty"`
	Nodes            []Node `json:"nodes"`
	Edges            []Edge `json:"edges"`
	OmittedRelations int    `json:"omittedRelations"`
}

type Node struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Type              string            `json:"type"`
	Provider          string            `json:"provider"`
	Service           string            `json:"service,omitempty"`
	Change            Change            `json:"change,omitempty"`
	MayReplace        bool              `json:"mayReplace,omitempty"`
	Stack             string            `json:"stack,omitempty"`
	StackRoot         bool              `json:"stackRoot,omitempty"`
	ReplacementOrder  ReplacementOrder  `json:"replacementOrder,omitempty"`
	ReplacementPaths  []string          `json:"replacementPaths,omitempty"`
	ReplacementReason ReplacementReason `json:"replacementReason,omitempty"`
}

type Evidence struct {
	Source   string `json:"source"`
	Resource string `json:"resource,omitempty"`
	Property string `json:"property,omitempty"`
	Label    string `json:"label,omitempty"`
	Details  string `json:"details,omitempty"`
}

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind Kind   `json:"kind"`
	// State distinguishes old and new topology without retaining raw resource data.
	State    string     `json:"state,omitempty"`
	Evidence []Evidence `json:"evidence"`
}

func (g *Graph) Normalize() {
	slices.SortFunc(g.Nodes, func(a, b Node) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(g.Edges, func(a, b Edge) int {
		return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To),
			cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.State, b.State))
	})
	for _, edge := range g.Edges {
		slices.SortFunc(edge.Evidence, func(a, b Evidence) int {
			return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Property, b.Property),
				cmp.Compare(a.Resource, b.Resource), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Details, b.Details))
		})
	}
}

func (g Graph) Validate() error {
	if g.SchemaVersion != 1 || g.OmittedRelations < 0 {
		return errors.New("invalid graph metadata")
	}
	nodes := make(map[string]bool, len(g.Nodes))
	for _, n := range g.Nodes {
		if n.ID == "" || n.Name == "" || n.Type == "" || nodes[n.ID] {
			return errors.New("invalid or duplicate graph node")
		}
		switch n.Change {
		case "", Unchanged, Create, Update, Delete, Replace:
		default:
			return errors.New("invalid change status")
		}
		if n.MayReplace && n.Change != Update {
			return errors.New("possible replacement requires update status")
		}
		switch n.ReplacementOrder {
		case "", DeleteBeforeCreate, CreateBeforeDelete:
		default:
			return errors.New("invalid replacement order")
		}
		switch n.ReplacementReason {
		case "", ReplacementTainted, ReplacementRequested, ReplacementTriggered:
		default:
			return errors.New("invalid replacement reason")
		}
		if n.Change != Replace && (n.ReplacementOrder != "" || len(n.ReplacementPaths) != 0 || n.ReplacementReason != "") {
			return errors.New("replacement metadata requires replace status")
		}
		nodes[n.ID] = true
	}
	type key struct {
		from, to string
		kind     Kind
		state    string
	}
	seen := map[key]bool{}
	parents := map[string]map[string]string{}
	for _, e := range g.Edges {
		k := key{e.From, e.To, e.Kind, e.State}
		if !nodes[e.From] || !nodes[e.To] || len(e.Evidence) == 0 || seen[k] {
			return errors.New("invalid or duplicate graph edge")
		}
		if e.Kind != Contains && e.Kind != DependsOn && e.Kind != ConnectsTo && e.Kind != Triggers {
			return errors.New("invalid edge kind")
		}
		if e.State != "" && e.State != "before" && e.State != "after" {
			return errors.New("invalid edge state")
		}
		for _, v := range e.Evidence {
			if v.Resource != "" && !nodes[v.Resource] {
				return errors.New("missing evidence resource")
			}
			if v.Source == "" {
				return errors.New("missing evidence source")
			}
		}
		seen[k] = true
		if e.Kind == Contains {
			if parents[e.State] == nil {
				parents[e.State] = map[string]string{}
			}
			if _, exists := parents[e.State][e.To]; exists {
				return errors.New("multiple resource parents")
			}
			parents[e.State][e.To] = e.From
		}
	}
	for _, p := range parents {
		visitedFrom := map[string]string{}
		for child := range p {
			// A repeated node on this walk is a cycle. Earlier walks reached a root.
			for n := child; n != ""; n = p[n] {
				start := visitedFrom[n]
				if start == child {
					return errors.New("cyclic resource parents")
				}
				if start != "" {
					break
				}
				visitedFrom[n] = child
			}
		}
	}
	return nil
}
