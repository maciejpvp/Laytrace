package diagram

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

type EvidenceItem struct {
	File          string `json:"file"`
	Symbol        string `json:"symbol,omitempty"`
	Line          *int   `json:"line,omitempty"`
	Basis         string `json:"basis"`
	Reason        string `json:"reason,omitempty"`
	Applicability string `json:"applicability,omitempty"`
}
type Component struct {
	Node
	Role           string         `json:"role,omitempty"`
	Responsibility string         `json:"responsibility,omitempty"`
	Technology     string         `json:"technology,omitempty"`
	Identifiers    []string       `json:"identifiers,omitempty"`
	Evidence       []EvidenceItem `json:"evidence,omitempty"`
	DependsOn      []string       `json:"dependsOn,omitempty"`
}
type Operation struct {
	Connection
	Kind      string         `json:"kind,omitempty"`
	Outcome   string         `json:"outcome,omitempty"`
	Primary   bool           `json:"primary,omitempty"`
	Evidence  []EvidenceItem `json:"evidence,omitempty"`
	DependsOn []string       `json:"dependsOn,omitempty"`
}
type Group struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Parent    string   `json:"parent,omitempty"`
	Members   []string `json:"members"`
	Collapsed bool     `json:"collapsed,omitempty"`
}
type Scope struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Kind        string         `json:"kind"`
	Environment string         `json:"environment,omitempty"`
	Nodes       []string       `json:"nodes"`
	Connections []string       `json:"connections"`
	PrimaryPath []string       `json:"primaryPath,omitempty"`
	Groups      []Group        `json:"groups,omitempty"`
	Evidence    []EvidenceItem `json:"evidence,omitempty"`
	DependsOn   []string       `json:"dependsOn,omitempty"`
}
type Vertex struct {
	ID             string         `json:"id"`
	Kind           string         `json:"kind"`
	Label          string         `json:"label,omitempty"`
	Component      string         `json:"component,omitempty"`
	TargetFunction string         `json:"targetFunction,omitempty"`
	Operation      *string        `json:"operation,omitempty"`
	Message        *Message       `json:"message,omitempty"`
	Condition      string         `json:"condition,omitempty"`
	Sync           string         `json:"sync,omitempty"`
	Ongoing        bool           `json:"ongoing,omitempty"`
	Change         *string        `json:"change,omitempty"`
	Evidence       []EvidenceItem `json:"evidence,omitempty"`
}
type Transition struct {
	ID       string         `json:"id"`
	From     string         `json:"from"`
	To       string         `json:"to"`
	Outcome  string         `json:"outcome,omitempty"`
	Primary  bool           `json:"primary,omitempty"`
	Retry    bool           `json:"retry,omitempty"`
	Change   *string        `json:"change,omitempty"`
	Evidence []EvidenceItem `json:"evidence,omitempty"`
}
type Process struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Change        *string        `json:"change,omitempty"`
	Applicability string         `json:"applicability,omitempty"`
	Vertices      []Vertex       `json:"vertices"`
	Transitions   []Transition   `json:"transitions"`
	Evidence      []EvidenceItem `json:"evidence,omitempty"`
	DependsOn     []string       `json:"dependsOn,omitempty"`
}
type Comparison struct {
	Base       string `json:"base,omitempty"`
	Target     string `json:"target,omitempty"`
	Scope      string `json:"scope,omitempty"`
	Limitation string `json:"limitation,omitempty"`
}
type Catalog struct {
	SchemaVersion int         `json:"schemaVersion"`
	Title         string      `json:"title"`
	Source        string      `json:"source,omitempty"`
	Nodes         []Component `json:"nodes"`
	Connections   []Operation `json:"connections"`
	Views         []Scope     `json:"views"`
	Workflows     []Process   `json:"workflows"`
	DefaultView   string      `json:"defaultView"`
	Comparison    *Comparison `json:"comparison,omitempty"`
}

func checkEvidence(items []EvidenceItem) error {
	for i, e := range items {
		if !required(e.File, 500) || path.IsAbs(e.File) || path.Clean(e.File) != e.File || e.File == "." || e.File == ".." || strings.HasPrefix(e.File, "../") || strings.ContainsAny(e.File, "\\:\x00") || e.Line != nil && *e.Line < 1 ||
			!one(e.Basis, "observed", "inferred", "proposed") || e.Basis == "inferred" && !required(e.Reason, 500) || !optional(e.Reason, 500) || !optional(e.Symbol, 500) || !optional(e.Applicability, 500) {
			return fmt.Errorf("evidence[%d]: expected relative file, basis and support for inference", i)
		}
	}
	return nil
}
func one(value string, choices ...string) bool { return slices.Contains(choices, value) }
func optional(value string, n int) bool        { return value == "" || required(value, n) }
func deleted(change *string) bool              { return change != nil && *change == "deleted" }

func (c *Catalog) document(icons []string) (*Document, error) {
	if !required(c.Title, 100) || !optional(c.Source, 500) || c.Views == nil || c.Workflows == nil || c.Connections == nil {
		return nil, fmt.Errorf("schemaVersion 2: expected title, views, workflows and connections")
	}
	d := &Document{SchemaVersion: 2, V2: c, Title: c.Title, Source: c.Source}
	refs := newReferences()
	catalog := View{Connections: []Connection{}}
	dependencies := map[string][]string{}
	historical := map[string]bool{}
	register := func(key string, change *string, ev []EvidenceItem, deps []string) error {
		if deleted(change) {
			historical[key] = true
		}
		dependencies[key] = deps
		if err := checkEvidence(ev); err != nil {
			return fmt.Errorf("%s.%w", key, err)
		}
		return nil
	}
	for i, n := range c.Nodes {
		if !optional(n.Role, 96) || !optional(n.Responsibility, 96) || !optional(n.Technology, 96) {
			return nil, fmt.Errorf("nodes[%d]: invalid role, responsibility or technology", i)
		}
		for _, id := range n.Identifiers {
			if !required(id, 500) {
				return nil, fmt.Errorf("nodes[%d].identifiers: invalid identifier", i)
			}
		}
		catalog.Nodes = append(catalog.Nodes, n.Node)
		if !idPattern.MatchString(n.ID) {
			return nil, fmt.Errorf("nodes[%d].id: invalid id", i)
		}
		if err := register("node:"+n.ID, n.Change, n.Evidence, n.DependsOn); err != nil {
			return nil, err
		}
	}
	operations := map[string]Operation{}
	for i, m := range c.Connections {
		if m.ID == nil || !idPattern.MatchString(*m.ID) || !one(m.Kind, "", "call", "reply", "event", "data") || !optional(m.Outcome, 96) {
			return nil, fmt.Errorf("connections[%d]: expected id and valid kind and outcome", i)
		}
		operations[*m.ID] = m
		catalog.Connections = append(catalog.Connections, m.Connection)
		if err := register("connection:"+*m.ID, m.Change, m.Evidence, m.DependsOn); err != nil {
			return nil, err
		}
	}
	// Only the catalog has no v1 per-view caps. Its internals retain v1 limits.
	if err := catalog.validate("", icons, refs, -1); err != nil {
		return nil, err
	}
	if err := catalog.checkHistory(historical); err != nil {
		return nil, err
	}
	d.Nodes = catalog.Nodes
	views, flows := map[string]bool{}, map[string]bool{}
	for i, v := range c.Views {
		p := fmt.Sprintf("views[%d]", i)
		if err := (Identity{ID: v.ID, Name: v.Name}).check(p, views); err != nil {
			return nil, err
		}
		if err := register("view:"+v.ID, nil, v.Evidence, v.DependsOn); err != nil {
			return nil, err
		}
		if err := v.validate(refs, operations, historical); err != nil {
			return nil, fmt.Errorf("%s.%w", p, err)
		}
	}
	for i, w := range c.Workflows {
		p := fmt.Sprintf("workflows[%d]", i)
		id := Identity{ID: w.ID, Name: w.Name, Status: Status{w.Change}}
		if err := id.check(p, flows); err != nil {
			return nil, err
		}
		if err := register("workflow:"+w.ID, w.Change, w.Evidence, w.DependsOn); err != nil {
			return nil, err
		}
		if err := w.validate(refs, historical); err != nil {
			return nil, fmt.Errorf("%s.%w", p, err)
		}
		d.Workflows = append(d.Workflows, Workflow{Identity: id})
	}
	for key, deps := range dependencies {
		for _, dep := range deps {
			if _, ok := dependencies[dep]; !ok {
				return nil, fmt.Errorf("%s.dependsOn: unknown typed reference", key)
			}
		}
	}
	kind, id, _ := strings.Cut(c.DefaultView, ":")
	if !(kind == "view" && views[id] || kind == "workflow" && flows[id] && !historical[c.DefaultView]) {
		return nil, fmt.Errorf("defaultView: expected existing view or current workflow")
	}
	if b := c.Comparison; b != nil {
		known := required(b.Base, 500) && required(b.Target, 500) && required(b.Scope, 500)
		unknown := b.Base == "" && b.Target == "" && b.Limitation != ""
		if !optional(b.Limitation, 500) || !optional(b.Scope, 500) || !(known || unknown) {
			return nil, fmt.Errorf("comparison: supply base, target and scope or a limitation")
		}
	}
	return d, nil
}

func (v Scope) validate(refs references, ops map[string]Operation, history map[string]bool) error {
	if !one(v.Kind, "application", "domain", "module", "code", "review", "infrastructure") || !optional(v.Environment, 96) || v.Kind == "infrastructure" && v.Environment == "" {
		return fmt.Errorf("kind: invalid kind or missing environment")
	}
	if len(v.Nodes) == 0 || v.Connections == nil {
		return fmt.Errorf("nodes: expected membership and connections")
	}
	nodes, links := map[string]bool{}, map[string]bool{}
	for _, id := range v.Nodes {
		if refs.functions[id] == nil || nodes[id] || v.Kind != "review" && history["node:"+id] {
			return fmt.Errorf("nodes: invalid, repeated or deleted member")
		}
		nodes[id] = true
	}
	for _, id := range v.Connections {
		m := ops[id]
		if !nodes[m.From] || !nodes[m.To] || links[id] || v.Kind != "review" && deleted(m.Change) {
			return fmt.Errorf("connections: unknown, repeated, outside membership or historical")
		}
		links[id] = true
	}
	for _, id := range v.PrimaryPath {
		if !links[id] || history["connection:"+id] {
			return fmt.Errorf("primaryPath: expected current connection in view")
		}
	}
	groups, assigned := map[string]bool{}, map[string]bool{}
	parents := map[string]string{}
	for i, g := range v.Groups {
		if err := (Identity{ID: g.ID, Name: g.Name}).check(fmt.Sprintf("groups[%d]", i), groups); err != nil {
			return err
		}
		if !one(g.Kind, "physical", "logical") || g.Members == nil {
			return fmt.Errorf("groups[%d]: expected kind and members", i)
		}
		for _, id := range g.Members {
			if !nodes[id] || assigned[id] {
				return fmt.Errorf("groups[%d].members: invalid or repeated member", i)
			}
			assigned[id] = true
		}
		parents[g.ID] = g.Parent
	}
	nonempty := map[string]bool{}
	for _, g := range v.Groups {
		if len(g.Members) > 0 {
			nonempty[g.ID] = true
		}
		nonempty[g.Parent] = true
	}
	done := map[string]bool{}
	for id := range parents {
		if !nonempty[id] {
			return fmt.Errorf("groups.members: empty group")
		}
		seen := map[string]bool{}
		for at := id; at != "" && !done[at]; at = parents[at] {
			if seen[at] || !groups[at] {
				return fmt.Errorf("groups.parent: unknown parent or cycle")
			}
			seen[at] = true
		}
		for k := range seen {
			done[k] = true
		}
	}
	return nil
}

func (v View) checkHistory(history map[string]bool) error {
	for i, n := range v.Nodes {
		if deleted(n.Change) {
			history["node:"+n.ID] = true
			continue
		}
		for _, f := range n.Functions {
			if deleted(f.Change) {
				history["function:"+n.ID+"/"+f.ID] = true
			}
		}
		for j, e := range n.Endpoints {
			if !deleted(e.Change) && e.TargetFunction != nil && history["function:"+n.ID+"/"+*e.TargetFunction] {
				return fmt.Errorf("nodes[%d].endpoints[%d]: historical targetFunction", i, j)
			}
		}
		if n.Internals != nil {
			if err := n.Internals.checkHistory(map[string]bool{}); err != nil {
				return fmt.Errorf("nodes[%d].internals.%w", i, err)
			}
		}
	}
	for i, m := range v.Connections {
		if !deleted(m.Change) && historicalEndpoint(m.Message, history) {
			return fmt.Errorf("connections[%d]: historical endpoint", i)
		}
	}
	return nil
}

func historicalEndpoint(m Message, history map[string]bool) bool {
	if history["node:"+m.From] || history["node:"+m.To] {
		return true
	}
	return m.Details != nil && m.Details.TargetFunction != nil && history["function:"+m.To+"/"+*m.Details.TargetFunction]
}

func (w Process) validate(refs references, history map[string]bool) error {
	ids, edges := map[string]bool{}, map[string]bool{}
	next, prev := map[string][]string{}, map[string][]string{}
	start := ""
	ends := []string{}
	if w.Transitions == nil {
		return fmt.Errorf("transitions: expected array")
	}
	if !optional(w.Applicability, 500) {
		return fmt.Errorf("applicability: expected short text")
	}
	for i, v := range w.Vertices {
		p := fmt.Sprintf("vertices[%d]", i)
		if !idPattern.MatchString(v.ID) || ids[v.ID] {
			return fmt.Errorf("%s.id: invalid or repeated", p)
		}
		ids[v.ID] = true
		if !optional(v.Label, 96) || !optional(v.Condition, 500) || deleted(v.Change) || (Status{v.Change}).checkChange(p) != nil {
			return fmt.Errorf("%s: invalid label, condition or change", p)
		}
		if err := checkEvidence(v.Evidence); err != nil {
			return fmt.Errorf("%s.%w", p, err)
		}
		if v.Kind != "interaction" && (v.Operation != nil || v.Message != nil || v.Condition != "") {
			return fmt.Errorf("%s.operation: only interactions carry messages", p)
		}
		if v.Kind == "interaction" && (v.Component != "" || v.TargetFunction != "") {
			return fmt.Errorf("%s: specify interaction destination on message", p)
		}
		missing := v.Component != "" && refs.functions[v.Component] == nil || v.TargetFunction != "" && !refs.functions[v.Component][v.TargetFunction]
		removed := history["node:"+v.Component] || history["function:"+v.Component+"/"+v.TargetFunction]
		if missing || removed && !deleted(w.Change) {
			return fmt.Errorf("%s.component: missing component or targetFunction", p)
		}
		if v.Sync != "" && v.Kind != "join" && v.Kind != "fork" {
			return fmt.Errorf("%s.sync: expected fork or join", p)
		}
		switch v.Kind {
		case "start":
			if start != "" {
				return fmt.Errorf("%s: duplicate start", p)
			}
			start = v.ID
		case "end":
			ends = append(ends, v.ID)
		case "interaction":
			call := Call{Message: v.Message, Operation: v.Operation}
			if err := call.check(p, refs); err != nil {
				return err
			}
			m := v.Message
			if !deleted(w.Change) && (v.Operation != nil && history["connection:"+*v.Operation] || m != nil && (deleted(m.Change) || historicalEndpoint(*m, history))) {
				return fmt.Errorf("%s.operation: historical interaction", p)
			}
		case "wait", "action", "decision":
			if !required(v.Label, 96) {
				return fmt.Errorf("%s.label: required", p)
			}
		case "merge":
		case "fork", "join":
			if !one(v.Sync, "all", "any") && !(v.Kind == "fork" && v.Sync == "independent") {
				return fmt.Errorf("%s.sync: specify synchronization", p)
			}
		default:
			return fmt.Errorf("%s.kind: unknown control", p)
		}
		if v.Ongoing {
			if v.Kind != "wait" || v.Label == "" {
				return fmt.Errorf("%s.ongoing: expected documented wait", p)
			}
			ends = append(ends, v.ID)
		}
	}
	if start == "" {
		return fmt.Errorf("vertices: missing start")
	}
	outcomes := map[string]map[string]bool{}
	primary := map[string]bool{}
	acyclic := map[string][]string{}
	for i, t := range w.Transitions {
		p := fmt.Sprintf("transitions[%d]", i)
		if !idPattern.MatchString(t.ID) || edges[t.ID] || !ids[t.From] || !ids[t.To] || deleted(t.Change) || (Status{t.Change}).checkChange(p) != nil {
			return fmt.Errorf("%s: invalid id, endpoint or change", p)
		}
		edges[t.ID] = true
		if err := checkEvidence(t.Evidence); err != nil {
			return fmt.Errorf("%s.%w", p, err)
		}
		if outcomes[t.From] == nil {
			outcomes[t.From] = map[string]bool{}
		}
		label := strings.TrimSpace(t.Outcome)
		if !optional(t.Outcome, 96) || t.Retry && label == "" || label != "" && outcomes[t.From][label] || t.Primary && primary[t.From] {
			return fmt.Errorf("%s.outcome: missing retry label or duplicate outcome or primary", p)
		}
		outcomes[t.From][label] = true
		primary[t.From] = primary[t.From] || t.Primary
		next[t.From] = append(next[t.From], t.To)
		prev[t.To] = append(prev[t.To], t.From)
		if !t.Retry {
			acyclic[t.From] = append(acyclic[t.From], t.To)
		}
	}
	controls := map[string]Vertex{}
	for i, v := range w.Vertices {
		controls[v.ID] = v
		in, out := len(prev[v.ID]), len(next[v.ID])
		valid := in > 0 && out == 1
		switch v.Kind {
		case "start":
			valid = in == 0 && out == 1
		case "end":
			valid = in > 0 && out == 0
		case "decision":
			valid = in > 0 && out >= 2 && !outcomes[v.ID][""]
		case "fork":
			valid = in > 0 && out >= 2
		case "merge", "join":
			valid = in >= 2 && out == 1
		case "wait":
			valid = valid || v.Ongoing && in > 0 && out == 0
		}
		if !valid {
			return fmt.Errorf("vertices[%d]: invalid control degree or outcome", i)
		}
	}
	if reachable([]string{start}, next) != len(ids) || reachable(ends, prev) != len(ids) {
		return fmt.Errorf("vertices: unreachable step or missing exit")
	}
	// Removing explicit retries must leave a DAG.
	degree := map[string]int{}
	for _, targets := range acyclic {
		for _, id := range targets {
			degree[id]++
		}
	}
	// A branch carries its own frame until the matching join. A merge cannot
	// synchronize siblings, and an exclusive decision cannot supply two join inputs.
	type branch struct {
		fork         string
		parent       *branch
		requiresJoin bool
	}
	active := map[string]*branch{}
	arrivals := map[string][]*branch{}
	joined := map[string]string{}
	queue := []string{start}
	for i := 0; i < len(queue); i++ {
		id := queue[i]
		v := controls[id]
		frame := active[id]
		if v.Kind == "join" {
			if frame == nil || controls[frame.fork].Sync != v.Sync || len(acyclic[frame.fork]) != len(prev[id]) || len(arrivals[id]) != len(prev[id]) {
				return fmt.Errorf("vertices: join requires matching parallel branches")
			}
			seen := map[*branch]bool{}
			for _, incoming := range arrivals[id] {
				if incoming == nil || incoming.fork != frame.fork || seen[incoming] {
					return fmt.Errorf("vertices: join mixes unrelated branches")
				}
				seen[incoming] = true
			}
			if joined[frame.fork] != "" {
				return fmt.Errorf("vertices: multiple joins for fork")
			}
			joined[frame.fork] = id
			frame = frame.parent
			active[id] = frame
		}
		if (v.Kind == "end" || v.Ongoing) && frame != nil && frame.requiresJoin {
			return fmt.Errorf("vertices: branch exits before join")
		}
		if v.Kind == "fork" && len(acyclic[id]) != len(next[id]) {
			return fmt.Errorf("vertices: fork cannot retry")
		}
		for _, target := range acyclic[id] {
			child := frame
			if v.Kind == "fork" {
				child = &branch{fork: id, parent: frame, requiresJoin: v.Sync == "all" || frame != nil && frame.requiresJoin}
			}
			if other, found := active[target]; found && other != child && controls[target].Kind != "join" {
				return fmt.Errorf("vertices: parallel branches require a join")
			}
			if controls[target].Kind == "join" {
				arrivals[target] = append(arrivals[target], child)
			}
			active[target] = child
			degree[target]--
			if degree[target] == 0 {
				queue = append(queue, target)
			}
		}
	}
	for _, v := range w.Vertices {
		if v.Kind == "fork" && v.Sync != "independent" && joined[v.ID] == "" {
			return fmt.Errorf("vertices: unmatched parallel fork")
		}
	}
	for _, t := range w.Transitions {
		if t.Retry && active[t.From] != active[t.To] {
			return fmt.Errorf("transitions: retry crosses parallel branches")
		}
	}
	if len(queue) != len(ids) {
		return fmt.Errorf("transitions: cycle requires labeled retry")
	}
	return nil
}

func reachable(queue []string, links map[string][]string) int {
	seen := map[string]bool{}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if !seen[id] {
			seen[id] = true
			queue = append(queue, links[id]...)
		}
	}
	return len(seen)
}
