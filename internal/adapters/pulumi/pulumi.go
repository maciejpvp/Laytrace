// Package pulumi translates export v3 and non-streaming preview JSON into a graph.
package pulumi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"

	"laytrace/internal/adapter"
	"laytrace/internal/changerules"
	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

// Only fields allowed to influence the public graph are decoded.
type resource struct {
	URN                     string                     `json:"urn"`
	Type                    string                     `json:"type"`
	Parent                  string                     `json:"parent"`
	Dependencies            []string                   `json:"dependencies"`
	PropertyDependencies    map[string][]string        `json:"propertyDependencies"`
	Provider                string                     `json:"provider"`
	ID                      string                     `json:"id"`
	RetainOnDelete          bool                       `json:"retainOnDelete"`
	AdditionalSecretOutputs []string                   `json:"additionalSecretOutputs"`
	Inputs                  map[string]json.RawMessage `json:"inputs"`
	Outputs                 map[string]json.RawMessage `json:"outputs"`
	effectiveTags           json.RawMessage
	previous                bool
}

const previousInstanceSuffix = " (previous instance)"
const awsProviderType = "pulumi:providers:aws"

func (r resource) identity() string {
	if r.previous {
		return r.URN + "\x00" + r.ID
	}
	return r.URN
}

type resourceState struct {
	res   resource
	state string
}

type step struct {
	Op             string    `json:"op"`
	URN            string    `json:"urn"`
	Old            *resource `json:"oldState"`
	New            *resource `json:"newState"`
	ReplaceReasons []string  `json:"replaceReasons"`
	DetailedDiff   map[string]struct {
		Kind string `json:"kind"`
	} `json:"detailedDiff"`
}

func id(urn string) string { return adapter.ResourceID(urn) }

// Source optionally supplies the fully qualified stack name missing from exports.
type Source struct {
	Reader io.Reader
	Stack  string
	tags   previewTagOutputs
}

func Read(r io.Reader) (graph.Graph, error) {
	return ReadSources(Source{Reader: r})
}

func ReadSources(sources ...Source) (graph.Graph, error) {
	return (Adapter{}).readSources(nil, sources...)
}

func (a Adapter) readSources(inventory *cost.Inventory, sources ...Source) (graph.Graph, error) {
	b := graphBuilder{
		graph:       adapter.NewGraph(),
		nodeIDs:     map[string]string{},
		roots:       map[string]string{},
		edges:       make(adapter.EdgeIndex),
		multi:       len(sources) > 1,
		changeRules: a.changeRules,
	}
	b.graph.ChangeRules = a.changeRules.Report()
	if len(sources) == 0 {
		return b.graph, errors.New("at least one input is required")
	}
	for _, source := range sources {
		if err := b.readSource(source); err != nil {
			if source.Stack != "" {
				err = fmt.Errorf("stack %q: %w", source.Stack, err)
			}
			return b.graph, err
		}
	}
	for _, entry := range b.resources {
		b.linkResource(entry)
	}
	b.linkAWSRelations()
	if b.preview {
		b.graph.PreviewProvider = "pulumi"
	}
	if inventory != nil {
		b.collectCosts(inventory)
	}
	err := adapter.FinalizeGraph(&b.graph)
	return b.graph, err
}

// ParseStackIdentity returns the project/stack portion shared with resource URNs.
func ParseStackIdentity(identity string) (string, bool) {
	parts := strings.Split(identity, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return "", false
	}
	return parts[1] + "/" + parts[2], true
}

type edgeKey struct {
	from, to string
	kind     graph.Kind
}

type graphBuilder struct {
	graph       graph.Graph
	nodeIDs     map[string]string
	roots       map[string]string
	edges       adapter.EdgeIndex
	resources   []resourceState
	multi       bool
	preview     bool
	changeRules *changerules.Rules
}

type document struct {
	Version    int `json:"version"`
	Deployment *struct {
		Resources []resource `json:"resources"`
	} `json:"deployment"`
	Steps json.RawMessage `json:"steps"`
}

func decodeDocument(reader io.Reader) (document, error) {
	var doc document
	decoder := json.NewDecoder(reader)
	if decoder.Decode(&doc) != nil {
		return doc, errors.New("invalid Pulumi JSON")
	}
	if !adapter.AtJSONEnd(decoder) {
		return doc, errors.New("expected one JSON document; streaming JSON is unsupported")
	}
	return doc, nil
}

func (b *graphBuilder) readSource(source Source) error {
	if source.Reader == nil {
		return errors.New("missing input reader")
	}
	var stack string
	if source.Stack != "" {
		var ok bool
		stack, ok = ParseStackIdentity(source.Stack)
		if !ok || b.roots[source.Stack] != "" {
			return errors.New("input stack names must be unique org/project/stack identities")
		}
	}
	doc, err := decodeDocument(source.Reader)
	if err != nil {
		return err
	}
	var root string
	switch {
	case doc.Deployment != nil && doc.Steps == nil:
		if doc.Version != 3 {
			return errors.New("unsupported Pulumi export version; expected version 3")
		}
		for _, res := range doc.Deployment.Resources {
			if err := b.addNode(res, "", stack, &root); err != nil {
				return err
			}
			b.resources = append(b.resources, resourceState{res, ""})
		}
	case doc.Deployment == nil && doc.Steps != nil:
		if err := b.readPreview(doc.Steps, stack, &root, source.tags); err != nil {
			return err
		}
	default:
		return errors.New("expected Pulumi export or preview steps")
	}
	if source.Stack == "" {
		return nil
	}
	if root == "" {
		return errors.New("named input must contain its stack root; include unchanged resources in preview")
	}
	b.roots[source.Stack] = root
	return nil
}

func (b *graphBuilder) addNode(res resource, change graph.Change, expectedStack string, root *string) error {
	parts := strings.Split(res.URN, "::")
	if len(parts) != 4 || !strings.HasPrefix(parts[0], "urn:pulumi:") || parts[1] == "" || parts[2] == "" || parts[3] == "" || res.Type == "" {
		return errors.New("invalid Pulumi resource identity")
	}
	identity := res.identity()
	if _, seen := b.nodeIDs[identity]; seen {
		return errors.New("duplicate Pulumi resource")
	}
	stack := parts[1] + "/" + strings.TrimPrefix(parts[0], "urn:pulumi:")
	if expectedStack != "" && expectedStack != stack {
		return errors.New("input stack identity does not match resource URN")
	}
	b.nodeIDs[identity] = ""
	isStackRoot := res.Type == "pulumi:pulumi:Stack"
	if isStackRoot && res.previous {
		return errors.New("invalid Pulumi stack root deletion")
	}
	if isStackRoot {
		if *root != "" {
			return errors.New("multiple stack roots in one input")
		}
		*root = res.URN
		if !b.multi {
			return nil
		}
	}
	if strings.HasPrefix(res.Type, "pulumi:providers:") &&
		(res.Type != awsProviderType || change == graph.Unchanged || !b.changeRules.AppliesTo(res.Type)) {
		return nil
	}
	nodeID := id(identity)
	name := parts[3]
	if res.previous {
		name += previousInstanceSuffix
	}
	b.nodeIDs[identity] = nodeID
	provider, path, _ := strings.Cut(res.Type, ":")
	service := ""
	if provider == "aws" {
		service = awsService(path)
	}
	b.graph.Nodes = append(b.graph.Nodes, graph.Node{
		ID: nodeID, Name: name, Type: res.Type, Provider: provider, Service: service,
		Change: change, Stack: stack, StackRoot: isStackRoot,
	})
	return nil
}

func (b *graphBuilder) readPreview(raw json.RawMessage, stack string, root *string, tags previewTagOutputs) error {
	var steps []step
	if json.Unmarshal(raw, &steps) != nil || steps == nil {
		return errors.New("invalid Pulumi preview steps")
	}
	b.preview = true
	replacements := replacementSteps(steps)
	for i, s := range steps {
		switch s.Op {
		case "refresh", "create-replacement", "discard-replaced", "remove-pending-replace", "import-replacement":
			continue
		case "delete-replaced":
			if s.Old == nil || s.Old.URN != s.URN {
				return errors.New("invalid Pulumi deletion of a replaced resource")
			}
			if !s.Old.RetainOnDelete && !replacements[s.oldIdentity()].logical {
				previous := *s.Old
				previous.previous = true
				nodeCount := len(b.graph.Nodes)
				if err := b.addNode(previous, graph.Delete, stack, root); err != nil {
					return err
				}
				if len(b.graph.Nodes) > nodeCount {
					b.evaluateChangeRules(&b.graph.Nodes[nodeCount], s.Old, nil)
				}
				b.resources = append(b.resources, resourceState{previous, "before"})
			}
			continue
		}
		// With --show-reads, external resources also appear in the preview. Keep
		// StackReference reads as dependency nodes without importing unrelated resources.
		if s.Op == "read-replacement" || (s.Op == "read" && s.New != nil && s.New.Type != stackReferenceType) {
			continue
		}
		change, err := normalizePreviewStep(&s)
		if err != nil {
			return err
		}
		res := s.New
		if res == nil {
			res = s.Old
		}
		nodeCount := len(b.graph.Nodes)
		if err := b.addNode(*res, change, stack, root); err != nil {
			return err
		}
		if len(b.graph.Nodes) > nodeCount {
			node := &b.graph.Nodes[nodeCount]
			node.Retained = change == graph.Delete && s.Old.RetainOnDelete
			if change == graph.Replace {
				node.ReplacementOrder = replacements[s.oldIdentity()].order(i)
				node.ReplacementPaths = s.replacementPaths()
			}
			if change != graph.Unchanged && s.Op != "read" && !node.Retained {
				if s.New != nil {
					s.New.effectiveTags = tags[previewTagKey(s.Op, s.URN, s.Old)]
				}
				b.evaluateChangeRules(node, s.Old, s.New)
			}
		}
		if s.Old != nil {
			b.resources = append(b.resources, resourceState{*s.Old, "before"})
		}
		if s.New != nil {
			b.resources = append(b.resources, resourceState{*s.New, "after"})
		}
	}
	return nil
}

func (b *graphBuilder) evaluateChangeRules(node *graph.Node, old, next *resource) {
	if b.changeRules.AppliesTo(node.Type) {
		b.changeRules.Evaluate(node, b.graph.ChangeRules, changeRuleSnapshot(old), changeRuleSnapshot(next))
	}
}

func changeRuleSnapshot(state *resource) changerules.Snapshot {
	if state == nil {
		return changerules.Snapshot{}
	}
	values := state.Inputs
	fields := make(map[string]any)
	// Pulumi's AWS provider serializes the configuration block as a JSON string.
	if raw := bytes.TrimSpace(values["defaultTags"]); state.Type == awsProviderType && len(raw) != 0 && raw[0] == '"' {
		var encoded string
		if json.Unmarshal(raw, &encoded) == nil && json.Valid([]byte(encoded)) && strings.HasPrefix(strings.TrimSpace(encoded), "{") {
			values = maps.Clone(values)
			values["defaultTags"] = json.RawMessage(encoded)
		} else {
			fields["defaultTags"] = true
		}
	}
	for key, raw := range values {
		if mask := ruleValueMask(raw); mask != nil {
			fields[key] = mask
		}
	}
	// A declared secret output can echo an input of the same name.
	for _, key := range state.AdditionalSecretOutputs {
		fields[key] = true
	}
	if strings.HasPrefix(state.Type, "aws:") {
		effective := state.effectiveTags
		if len(effective) == 0 {
			effective = bytes.TrimSpace(state.Outputs["tagsAll"])
		}
		if len(effective) == 0 || effective[0] != '{' {
			fields["tagsAll"] = true
		} else {
			values = make(map[string]json.RawMessage, len(state.Inputs)+1)
			maps.Copy(values, state.Inputs)
			values["tagsAll"] = effective
			// Effective tags can echo inputs even when the provider did not mark its output.
			if mask := mergeTagMasks(fields["tags"], fields["tagsAll"], ruleValueMask(effective)); mask != nil {
				fields["tagsAll"] = mask
			}
		}
	}
	unknown, _ := json.Marshal(fields)
	return changerules.Snapshot{Values: values, Partial: state.Inputs == nil, Unknown: unknown}
}

func mergeTagMasks(masks ...any) any {
	maskedKeys := map[string]any{}
	for _, mask := range masks {
		switch mask := mask.(type) {
		case bool:
			if mask {
				return true
			}
		case map[string]any:
			for key := range mask {
				maskedKeys[key] = true
			}
		}
	}
	if len(maskedKeys) == 0 {
		return nil
	}
	return maskedKeys
}

func ruleValueMask(raw json.RawMessage) any {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&value) != nil {
		return true
	}
	return changerules.UnresolvedMask(value, unavailableRuleValue)
}

func unavailableRuleValue(value any) bool {
	switch value := value.(type) {
	case string:
		return value == "[secret]" || strings.Contains(value, unknownValue)
	case map[string]any:
		_, wrapped := value["4dabf18193072939515e22adb298388d"]
		return wrapped
	}
	return false
}

func normalizePreviewStep(s *step) (graph.Change, error) {
	var change graph.Change
	// shortcut: logical preview operations only, extend with fixtures for other Pulumi operations.
	switch s.Op {
	case "same":
		change = graph.Unchanged
	case "create":
		change = graph.Create
	case "update":
		change = graph.Update
	case "delete":
		change = graph.Delete
	case "replace":
		change = graph.Replace
	case "read":
		if s.New == nil || s.New.Type != stackReferenceType {
			return "", errors.New("invalid Pulumi stack reference read")
		}
		change = graph.Unchanged
		if s.Old == nil {
			change = graph.Create
		} else {
			old, _ := stackReferenceTarget(*s.Old)
			if next, _ := stackReferenceTarget(*s.New); old != next {
				change = graph.Update
			}
		}
	default:
		return "", errors.New("unsupported Pulumi preview operation")
	}
	if s.URN == "" || (s.Old != nil && s.Old.URN != s.URN) || (s.New != nil && s.New.URN != s.URN) {
		return "", errors.New("inconsistent preview resource identity")
	}
	if (change == graph.Create && s.New == nil) || (change == graph.Delete && s.Old == nil) ||
		((change == graph.Update || change == graph.Replace) && (s.Old == nil || s.New == nil)) ||
		(s.Old == nil && s.New == nil) {
		return "", errors.New("missing preview resource state")
	}
	if change != graph.Unchanged {
		return change, nil
	}
	if s.Old == nil {
		s.Old = s.New
	} else if s.New == nil {
		s.New = s.Old
	}
	// Unchanged preview registrations can omit IDs and provider outputs.
	if s.New.ID == "" {
		s.New.ID = s.Old.ID
	}
	if len(s.New.Outputs) == 0 {
		s.New.Outputs = s.Old.Outputs
	}
	return change, nil
}

func (b *graphBuilder) link(from, to string, kind graph.Kind, state string, evidence graph.Evidence) {
	from, to = b.nodeIDs[from], b.nodeIDs[to]
	if from == "" || to == "" {
		b.graph.OmittedRelations++
		return
	}
	b.edges.Add(&b.graph, from, to, kind, state, evidence)
}

const stackReferenceType = "pulumi:pulumi:StackReference"

func stackReferenceTarget(r resource) (name, property string) {
	if name := scalar(r.Inputs["name"]); name != "" {
		return name, "inputs.name"
	}
	return r.ID, "id"
}

func (b *graphBuilder) linkResource(entry resourceState) {
	r := entry.res
	identity := r.identity()
	if b.nodeIDs[identity] == "" {
		return
	}
	if b.multi && r.Type == stackReferenceType {
		target, property := stackReferenceTarget(r)
		root := b.roots[target]
		b.link(identity, root, graph.DependsOn, entry.state, graph.Evidence{Source: "stackReference", Property: property})
	}
	if r.Parent != "" {
		b.link(r.Parent, identity, graph.Contains, entry.state, graph.Evidence{Source: "parent"})
	}
	for _, dep := range r.Dependencies {
		b.link(identity, dep, graph.DependsOn, entry.state, graph.Evidence{Source: "dependencies"})
	}
	for property, deps := range r.PropertyDependencies {
		for _, dep := range deps {
			b.link(identity, dep, graph.DependsOn, entry.state, graph.Evidence{Source: "propertyDependencies", Property: property})
		}
	}
}
