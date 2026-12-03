// Package terraform builds graphs from Terraform plans.
package terraform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"

	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

type Adapter struct{}

func (Adapter) ReadInputs(inputs []string, open func(string) (io.Reader, error), inventory *cost.Inventory) (graph.Graph, error) {
	if len(inputs) < 1 || len(inputs) > 2 {
		return graph.Graph{}, errors.New("Terraform requires a plan JSON file and accepts one optional Terraform plan graph")
	}
	reader, err := open(inputs[0])
	if err != nil {
		return graph.Graph{}, err
	}
	var dependencies io.Reader
	if len(inputs) == 2 {
		dependencies, err = open(inputs[1])
		if err != nil {
			return graph.Graph{}, err
		}
	}
	return readPlan(reader, dependencies, previewSources{}, inventory)
}

type plan struct {
	Version string `json:"format_version"`
	Errored bool   `json:"errored"`
	Config  struct {
		Root *moduleConfig `json:"root_module"`
	} `json:"configuration"`
	Prior struct {
		Values values `json:"values"`
	} `json:"prior_state"`
	Planned *values          `json:"planned_values"`
	Changes []resourceChange `json:"resource_changes"`
}

type values struct {
	Root valueModule `json:"root_module"`
}

type valueModule struct {
	Resources []resource    `json:"resources"`
	Children  []valueModule `json:"child_modules"`
}

type resource struct {
	Address   string                     `json:"address"`
	Mode      string                     `json:"mode"`
	Type      string                     `json:"type"`
	Name      string                     `json:"name"`
	Provider  string                     `json:"provider_name"`
	DependsOn []string                   `json:"depends_on"`
	Deposed   string                     `json:"deposed_key"`
	Values    map[string]json.RawMessage `json:"values"`
	Sensitive map[string]json.RawMessage `json:"sensitive_values"`
}

func (r resource) value(field string) string {
	var value string
	if r.sensitive(field) {
		return ""
	}
	_ = json.Unmarshal(r.Values[field], &value)
	return value
}

func (r resource) sensitive(field string) bool {
	mask, exists := r.Sensitive[field]
	return exists && string(mask) != "false"
}

type resourceChange struct {
	resource
	PreviousAddress string `json:"previous_address"`
	Deposed         string `json:"deposed"`
	Change          struct {
		Actions         []string                   `json:"actions"`
		Before          map[string]json.RawMessage `json:"before"`
		After           map[string]json.RawMessage `json:"after"`
		BeforeSensitive json.RawMessage            `json:"before_sensitive"`
		AfterSensitive  json.RawMessage            `json:"after_sensitive"`
		AfterUnknown    json.RawMessage            `json:"after_unknown"`
	} `json:"change"`
}

var planVersion = regexp.MustCompile(`^1\.[0-9]+$`)

func readPlan(reader, dependencies io.Reader, sources previewSources, inventory *cost.Inventory) (graph.Graph, error) {
	var doc plan
	decoder := json.NewDecoder(reader)
	var extra json.RawMessage
	if decoder.Decode(&doc) != nil || decoder.Decode(&extra) != io.EOF {
		return graph.Graph{}, errors.New("expected one Terraform JSON plan from terraform show -json")
	}
	if doc.Errored {
		return graph.Graph{}, errors.New("cannot render an errored Terraform plan")
	}
	if doc.Config.Root == nil || doc.Planned == nil {
		return graph.Graph{}, errors.New("expected one Terraform JSON plan from terraform show -json")
	}
	if !planVersion.MatchString(doc.Version) {
		return graph.Graph{}, errors.New("unsupported Terraform JSON plan version; expected 1.x")
	}
	var locals map[string][]string
	if dependencies != nil {
		var err error
		locals, err = readLocalDependencies(dependencies)
		if err != nil {
			return graph.Graph{}, err
		}
	}
	if len(sources.locals) != 0 && locals == nil {
		locals = map[string][]string{}
	}
	for name, refs := range sources.locals {
		// Native HCL preserves instance selectors that the DOT graph broadens.
		locals[name] = refs
	}
	return doc.buildGraph(locals, sources, inventory)
}

func (doc plan) buildGraph(locals map[string][]string, sources previewSources, inventory *cost.Inventory) (graph.Graph, error) {
	before, after := map[string]resource{}, map[string]resource{}
	if err := doc.Prior.Values.Root.collect(before); err != nil {
		return graph.Graph{}, err
	}
	if err := doc.Planned.Root.collect(after); err != nil {
		return graph.Graph{}, err
	}
	changes := map[string]graph.Change{}
	moves := map[string]string{}
	for _, entry := range doc.Changes {
		if entry.Deposed != "" {
			continue
		}
		res := entry.resource
		if !res.valid() || changes[res.Address] != "" {
			return graph.Graph{}, errors.New("invalid or duplicate Terraform resource change")
		}
		change, err := changeStatus(entry.Change.Actions)
		if err != nil {
			return graph.Graph{}, err
		}
		changes[res.Address] = change
		if previous := entry.PreviousAddress; previous != "" && previous != res.Address {
			if len(splitAddress(previous)) == 0 || moves[previous] != "" {
				return graph.Graph{}, errors.New("invalid or duplicate previous Terraform resource address")
			}
			moves[previous] = res.Address
		}
		if change == graph.Delete {
			delete(after, res.Address)
			if _, exists := before[res.Address]; !exists {
				if _, moved := before[entry.PreviousAddress]; !moved {
					before[res.Address] = res
				}
			}
		} else if _, exists := after[res.Address]; !exists {
			after[res.Address] = res
		}
	}

	g := graph.Graph{SchemaVersion: 1, PreviewProvider: "terraform", Nodes: []graph.Node{}, Edges: []graph.Edge{}}
	nodes := map[string]graph.Node{}
	beforeIDs := map[string]string{}
	for address, res := range before {
		current := address
		if moved := moves[address]; moved != "" {
			if _, exists := before[moved]; !exists {
				current = moved
			}
		}
		node := res.node(current, changes[current])
		beforeIDs[address] = node.ID
		nodes[current] = node
	}
	for address, res := range after {
		nodes[address] = res.node(address, changes[address])
	}
	for _, node := range nodes {
		g.Nodes = append(g.Nodes, node)
	}

	links := planLinks{graph: &g, indices: map[edgeKey]int{}}
	addPriorDependencies(before, beforeIDs, &links)
	addPlannedDependencies(after, doc.Config.Root, nodes, locals, sources, &links)
	g.Normalize()
	if err := g.Validate(); err != nil {
		return g, err
	}
	if inventory != nil {
		doc.collectCosts(inventory, before, after, beforeIDs, nodes, changes)
	}
	return g, nil
}

func (m valueModule) collect(resources map[string]resource) error {
	for _, res := range m.Resources {
		if res.Deposed != "" {
			continue
		}
		if _, exists := resources[res.Address]; exists || !res.valid() {
			return errors.New("invalid or duplicate Terraform resource instance")
		}
		resources[res.Address] = res
	}
	for _, child := range m.Children {
		if err := child.collect(resources); err != nil {
			return err
		}
	}
	return nil
}

func (r resource) valid() bool {
	parts := splitAddress(r.Address)
	local := parts[len(moduleParts(parts)):]
	if r.Mode == "data" && len(local) == 3 && local[0].name == "data" && local[0].key == "" {
		local = local[1:]
	} else if r.Mode != "managed" {
		return false
	}
	return len(local) == 2 && local[0].name == r.Type && local[0].key == "" && local[1].name == r.Name
}

func (r resource) node(address string, change graph.Change) graph.Node {
	sum := sha256.Sum256([]byte("terraform\x00" + address))
	parts := splitAddress(address)
	stack := joinAddress(moduleParts(parts), true)
	if stack == "" {
		stack = "Terraform root"
	}
	provider := r.Provider[strings.LastIndex(r.Provider, "/")+1:]
	if provider == "" {
		provider, _, _ = strings.Cut(r.Type, "_")
	}
	service := ""
	if provider == "aws" {
		service = awsService(r.Type)
	}
	if change == "" {
		change = graph.Unchanged
	}
	name := parts[len(parts)-1].String()
	if r.Mode == "data" {
		name = "data." + name
	} else if modules := moduleParts(parts); r.Type == "aws_lambda_function" && r.Name == "this" && len(modules) > 0 {
		name = modules[len(modules)-1].String() + parts[len(parts)-1].key
	}
	for _, field := range []string{"function_name", "name", "bucket"} {
		if value := r.value(field); r.Mode == "managed" && provider == "aws" && displayName.MatchString(value) {
			name = value
			break
		}
	}
	return graph.Node{ID: hex.EncodeToString(sum[:]), Name: name, Type: r.Type, Provider: provider, Service: service, Stack: stack, Change: change}
}

var displayName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)

func awsService(resourceType string) string {
	switch {
	case strings.HasPrefix(resourceType, "aws_api_gateway_"), strings.HasPrefix(resourceType, "aws_apigatewayv2_"):
		return "api-gateway"
	case strings.HasPrefix(resourceType, "aws_cloudwatch_event_"):
		return "eventbridge"
	case strings.HasPrefix(resourceType, "aws_sfn_"):
		return "step-functions"
	}
	service, _, _ := strings.Cut(strings.TrimPrefix(resourceType, "aws_"), "_")
	return service
}

func changeStatus(actions []string) (graph.Change, error) {
	if len(actions) == 1 {
		switch actions[0] {
		case "no-op", "read":
			return graph.Unchanged, nil
		case "create":
			return graph.Create, nil
		case "update":
			return graph.Update, nil
		case "delete":
			return graph.Delete, nil
		}
	}
	if slices.Equal(actions, []string{"delete", "create"}) || slices.Equal(actions, []string{"create", "delete"}) {
		return graph.Replace, nil
	}
	return "", errors.New("unsupported Terraform resource action")
}

type edgeKey struct {
	from, to, state string
	kind            graph.Kind
}

type planLinks struct {
	graph   *graph.Graph
	indices map[edgeKey]int
}

func (b *planLinks) link(from, to, state, source string) {
	b.addEdge(from, to, state, graph.DependsOn, graph.Evidence{Source: source, Resource: from})
}

func (b *planLinks) addEdge(from, to, state string, kind graph.Kind, evidence graph.Evidence) {
	if from == "" || to == "" || from == to {
		return
	}
	key := edgeKey{from, to, state, kind}
	if index, exists := b.indices[key]; exists {
		edge := &b.graph.Edges[index]
		if !slices.Contains(edge.Evidence, evidence) {
			edge.Evidence = append(edge.Evidence, evidence)
		}
		return
	}
	b.indices[key] = len(b.graph.Edges)
	b.graph.Edges = append(b.graph.Edges, graph.Edge{
		From: from, To: to, Kind: kind, State: state, Evidence: []graph.Evidence{evidence},
	})
}
