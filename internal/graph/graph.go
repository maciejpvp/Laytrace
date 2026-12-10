// Package graph defines the source-independent model consumed by renderers.
package graph

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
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
	ForgetBeforeCreate ReplacementOrder = "forget-before-create"
	CreateBeforeForget ReplacementOrder = "create-before-forget"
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
	SchemaVersion    int               `json:"schemaVersion"`
	Simulated        bool              `json:"simulated,omitempty"`
	PreviewProvider  string            `json:"previewProvider,omitempty"`
	CDKDiffMethod    string            `json:"cdkDiffMethod,omitempty"`
	Nodes            []Node            `json:"nodes"`
	Edges            []Edge            `json:"edges"`
	OmittedRelations int               `json:"omittedRelations"`
	ChangeRules      *ChangeRuleReport `json:"changeRules,omitempty"`
}

type ChangeRuleReport struct {
	Rules     []ChangeRule `json:"rules"`
	Evaluated []string     `json:"evaluated,omitempty"`
	Skipped   []string     `json:"skipped,omitempty"`
}

type ChangeRule struct {
	ID          string   `json:"id"`
	Message     string   `json:"message"`
	Path        []string `json:"path"`
	Color       string   `json:"color,omitempty"`
	Unavailable int      `json:"unavailable,omitempty"`
}

// ChangeRuleValues stores JSON literals so the viewer can display numbers exactly.
// An omitted literal represents a missing field.
type ChangeRuleValues struct {
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

var changeRuleColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

func ValidChangeRuleColor(color string) bool { return changeRuleColor.MatchString(color) }

func validRuleValue(value string) bool {
	if value == "" {
		return true
	}
	value = strings.TrimSpace(value)
	return value != "" && value[0] != '{' && value[0] != '[' && json.Valid([]byte(value))
}

type Node struct {
	ID                    string                      `json:"id"`
	Name                  string                      `json:"name"`
	Type                  string                      `json:"type"`
	Provider              string                      `json:"provider"`
	Service               string                      `json:"service,omitempty"`
	Change                Change                      `json:"change,omitempty"`
	MayReplace            bool                        `json:"mayReplace,omitempty"`
	Retained              bool                        `json:"retained,omitempty"`
	Stack                 string                      `json:"stack,omitempty"`
	StackRoot             bool                        `json:"stackRoot,omitempty"`
	ReplacementOrder      ReplacementOrder            `json:"replacementOrder,omitempty"`
	ReplacementPaths      []string                    `json:"replacementPaths,omitempty"`
	ReplacementReason     ReplacementReason           `json:"replacementReason,omitempty"`
	ChangeRuleMatches     []string                    `json:"changeRuleMatches,omitempty"`
	ChangeRuleUnavailable []string                    `json:"changeRuleUnavailable,omitempty"`
	ChangeRuleValues      map[string]ChangeRuleValues `json:"changeRuleValues,omitempty"`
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
	rules := map[string]bool{}
	if g.ChangeRules != nil {
		if g.ChangeRules.Rules == nil {
			return errors.New("graph change rules require a rules array")
		}
		for _, rule := range g.ChangeRules.Rules {
			if rule.ID == "" || rule.Message == "" || len(rule.Path) == 0 || rule.Unavailable < 0 || rules[rule.ID] ||
				(rule.Color != "" && !ValidChangeRuleColor(rule.Color)) {
				return errors.New("invalid or duplicate graph change rule")
			}
			rules[rule.ID] = true
		}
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
		if n.Retained && n.Change != Delete {
			return errors.New("retained resource requires delete status")
		}
		switch n.ReplacementOrder {
		case "", DeleteBeforeCreate, CreateBeforeDelete, ForgetBeforeCreate, CreateBeforeForget:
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
		for _, id := range n.ChangeRuleMatches {
			if !rules[id] {
				return errors.New("missing graph change rule")
			}
		}
		for _, id := range n.ChangeRuleUnavailable {
			if !rules[id] || slices.Contains(n.ChangeRuleMatches, id) {
				return errors.New("invalid unavailable graph change rule")
			}
		}
		for id, values := range n.ChangeRuleValues {
			if !rules[id] || !slices.Contains(n.ChangeRuleMatches, id) ||
				(values.Before == "" && values.After == "") ||
				!validRuleValue(values.Before) || !validRuleValue(values.After) {
				return errors.New("invalid graph change rule values")
			}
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
