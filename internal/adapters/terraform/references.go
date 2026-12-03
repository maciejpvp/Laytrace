package terraform

import (
	"encoding/json"
	"strings"

	"laytrace/internal/graph"
)

func addPriorDependencies(resources map[string]resource, ids map[string]string, links *planLinks) {
	type instance struct {
		id      string
		address []addressPart
	}
	instances := map[string][]instance{}
	addresses := make(map[string][]addressPart, len(resources))
	for address := range resources {
		parts := splitAddress(address)
		addresses[address] = parts
		declaration := joinAddress(parts, false)
		instances[declaration] = append(instances[declaration], instance{ids[address], parts})
	}
	for address, res := range resources {
		owner := moduleParts(addresses[address])
		seen := map[string]bool{}
		for _, dependency := range res.DependsOn {
			if seen[dependency] {
				continue
			}
			seen[dependency] = true
			parts := splitAddress(dependency)
			found := false
			for _, candidate := range instances[joinAddress(parts, false)] {
				if matchesPriorAddress(parts, candidate.address, owner) {
					found = true
					links.link(ids[address], candidate.id, "before", "terraform_state_dependency")
				}
			}
			if !found {
				links.graph.OmittedRelations++
			}
		}
	}
}

func matchesPriorAddress(dependency, candidate, owner []addressPart) bool {
	for i, part := range dependency {
		if part.key != "" && part.key != candidate[i].key {
			return false
		}
	}
	// State records module declarations. Resolve a shared module prefix in the
	// owner's instance, while still honoring any explicit dependency selectors.
	modules := moduleParts(dependency)
	for i := 1; i < min(len(owner), len(modules)); i += 2 {
		if owner[i].name != modules[i].name || (modules[i].key != "" && modules[i].key != owner[i].key) {
			break
		}
		if owner[i].key != candidate[i].key {
			return false
		}
	}
	return true
}

type expression struct {
	References []string `json:"references"`
}

type referenceGroups [][]string

func (refs *referenceGroups) UnmarshalJSON(raw []byte) error {
	switch raw[0] {
	case '{':
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return err
		}
		if len(object) == 1 {
			if _, constant := object["constant_value"]; constant {
				return nil
			}
			var leaf []string
			if value, ok := object["references"]; ok && json.Unmarshal(value, &leaf) == nil {
				*refs = append(*refs, leaf)
				return nil
			}
		}
		for _, child := range object {
			if err := refs.UnmarshalJSON(child); err != nil {
				return err
			}
		}
	case '[':
		var children []json.RawMessage
		if err := json.Unmarshal(raw, &children); err != nil {
			return err
		}
		for _, child := range children {
			if err := refs.UnmarshalJSON(child); err != nil {
				return err
			}
		}
	}
	return nil
}

type configDependencies struct {
	DependsOn []string    `json:"depends_on"`
	Count     *expression `json:"count_expression"`
	ForEach   *expression `json:"for_each_expression"`
}

type configResource struct {
	configDependencies
	Address     string                     `json:"address"`
	Expressions map[string]referenceGroups `json:"expressions"`
}

type moduleCall struct {
	configDependencies
	Expressions map[string]expression `json:"expressions"`
	Module      moduleConfig          `json:"module"`
}

type moduleOutput struct {
	Expression expression `json:"expression"`
	DependsOn  []string   `json:"depends_on"`
}

type moduleConfig struct {
	Resources []configResource        `json:"resources"`
	Calls     map[string]*moduleCall  `json:"module_calls"`
	Outputs   map[string]moduleOutput `json:"outputs"`
}

type moduleScope struct {
	parent    *moduleScope
	address   string
	call      *moduleCall
	config    *moduleConfig
	children  map[string]map[string]*moduleScope
	resources map[string]map[string]string
	configs   map[string]configResource
}

func (scope *moduleScope) addChild(part addressPart) *moduleScope {
	child := &moduleScope{
		parent: scope, address: scope.qualify("module." + part.name),
		children: map[string]map[string]*moduleScope{}, resources: map[string]map[string]string{},
	}
	if scope.config != nil {
		child.call = scope.config.Calls[part.name]
		if child.call != nil {
			child.config = &child.call.Module
		}
	}
	if scope.children[part.name] == nil {
		scope.children[part.name] = map[string]*moduleScope{}
	}
	scope.children[part.name][part.key] = child
	return child
}

func (scope *moduleScope) qualify(address string) string {
	if scope.address == "" {
		return address
	}
	return scope.address + "." + address
}

func addPlannedDependencies(resources map[string]resource, config *moduleConfig, nodes map[string]graph.Node, locals map[string][]string, sources previewSources, links *planLinks) {
	root := &moduleScope{config: config, children: map[string]map[string]*moduleScope{}, resources: map[string]map[string]string{}}
	scopes := []*moduleScope{root}
	flows := awsFlows{resources: make(map[string]flowResource, len(resources)), locals: locals, sources: sources, links: links}
	for address, resource := range resources {
		parts := splitAddress(address)
		modules := moduleParts(parts)
		scope := root
		for i := 1; i < len(modules); i += 2 {
			part := modules[i]
			child := scope.children[part.name][part.key]
			if child == nil {
				child = scope.addChild(part)
				scopes = append(scopes, child)
			}
			scope = child
		}
		local := parts[len(modules):]
		declaration := joinAddress(local, false)
		if scope.resources[declaration] == nil {
			scope.resources[declaration] = map[string]string{}
		}
		node := nodes[address]
		scope.resources[declaration][local[len(local)-1].key] = node.ID
		if resource.Mode == "managed" {
			flows.resources[node.ID] = flowResource{resource: resource, scope: scope}
		}
	}
	for _, scope := range scopes {
		if scope.config == nil {
			continue
		}
		scope.configs = make(map[string]configResource, len(scope.config.Resources))
		for _, config := range scope.config.Resources {
			scope.configs[config.Address] = config
		}
		for _, config := range scope.config.Resources {
			for _, id := range scope.resources[config.Address] {
				d := newDependencies(locals, func(to, source string) {
					links.link(id, to, "after", source)
				})
				d.add(scope, config.configDependencies)
				for _, property := range config.Expressions {
					for _, refs := range property {
						d.expression(scope, refs, "terraform_reference")
					}
				}
				for module := scope; module.parent != nil; module = module.parent {
					if module.call != nil {
						d.add(module.parent, module.call.configDependencies)
					}
				}
				links.graph.OmittedRelations += len(d.missing)
				if res, ok := flows.resources[id]; ok {
					res.config = config
					flows.resources[id] = res
				}
			}
		}
	}
	flows.values = map[[3]string][]string{}
	flows.indexValues()
	flows.v2Routes = map[string]bool{}
	for _, res := range flows.resources {
		if res.Type == "aws_apigatewayv2_route" {
			id := flows.v2Integration(res)
			api := flows.resolve(res, "api_id", "id", v2APIType)
			if id != "" && api != "" && api == flows.resolve(flows.resources[id], "api_id", "id", v2APIType) {
				flows.v2Routes[id] = true
			}
		}
	}
	for id := range flows.resources {
		flows.link(id)
	}
}

type scopedReference struct {
	scope  *moduleScope
	target string
	source string
}

type dependencies struct {
	link       func(to, source string)
	locals     map[string][]string
	seen       map[scopedReference]bool
	missing    map[scopedReference]bool
	visitInput func(*moduleScope, string)
}

func newDependencies(locals map[string][]string, link func(string, string)) dependencies {
	return dependencies{link: link, locals: locals, seen: map[scopedReference]bool{}, missing: map[scopedReference]bool{}}
}

func (d *dependencies) add(scope *moduleScope, config configDependencies) {
	for _, ref := range config.DependsOn {
		d.resolve(scope, splitAddress(ref), "terraform_depends_on")
	}
	for _, expr := range []*expression{config.Count, config.ForEach} {
		if expr != nil {
			d.expression(scope, expr.References, "terraform_reference")
		}
	}
}

func (d *dependencies) expression(scope *moduleScope, refs []string, source string) {
	var previous string
	for _, ref := range refs {
		// Terraform emits each traversal from most specific to least specific.
		// The implied prefix must not turn a single-instance reference into a fan-out.
		if !strings.HasPrefix(previous, ref+".") && !strings.HasPrefix(previous, ref+"[") {
			parts := splitAddress(ref)
			if len(parts) < 2 {
				previous = ""
				continue
			}
			d.resolve(scope, parts, source)
		}
		previous = ref
	}
}

func (d *dependencies) resolve(scope *moduleScope, parts []addressPart, source string) {
	if len(parts) < 2 {
		return
	}
	kind := parts[0].name
	switch kind {
	case "data":
		if len(parts) < 3 {
			return
		}
		parts = parts[:3]
	case "module":
		parts = parts[:min(len(parts), 3)]
		if len(parts) == 3 {
			parts[2].key = ""
		}
	case "var", "local":
		parts = parts[:2]
		parts[1].key = ""
	case "count", "each", "path", "self", "terraform":
		return
	default:
		parts = parts[:2]
	}
	target := scopedReference{scope, joinAddress(parts, true), source}
	if d.seen[target] {
		return
	}
	d.seen[target] = true
	switch kind {
	case "var":
		if scope.call != nil {
			if d.visitInput != nil {
				d.visitInput(scope, parts[1].name)
			}
			d.expression(scope.parent, scope.call.Expressions[parts[1].name].References, source)
		}
		return
	case "local":
		// shortcut: plan JSON omits local expressions, so resolving them requires the plan graph.
		if refs, exists := d.locals[scope.qualify(target.target)]; exists {
			for _, ref := range refs {
				d.resolve(scope, splitAddress(ref), "terraform_plan_graph")
			}
			return
		}
	case "module":
		output := ""
		if len(parts) == 3 {
			output = parts[2].name
		}
		if d.resolveModule(scope, parts[1], output, source) {
			return
		}
	default:
		if d.visitInput != nil && kind == "data" && parts[1].name == "external" {
			// A templated API body may get its routes from an external data source.
			for _, refs := range scope.configs[joinAddress(parts, false)].Expressions["query"] {
				d.expression(scope, refs, source)
			}
		}
		instances := scope.resources[joinAddress(parts, false)]
		if key := parts[len(parts)-1].key; key != "" {
			if id := instances[key]; id != "" {
				d.link(id, source)
				return
			}
		} else if len(instances) > 0 {
			for _, id := range instances {
				d.link(id, source)
			}
			return
		}
	}
	target.source = ""
	d.missing[target] = true
}

func (d *dependencies) resolveModule(scope *moduleScope, module addressPart, name, source string) bool {
	if len(scope.children[module.name]) == 0 && module.key == "" && scope.config != nil {
		// A module that only forwards inputs need not appear in planned_values.
		if call := scope.config.Calls[module.name]; call != nil && call.Count == nil && call.ForEach == nil {
			scope.addChild(module)
		}
	}
	found := false
	for key, child := range scope.children[module.name] {
		if module.key != "" && key != module.key {
			continue
		}
		if name == "" {
			found = true
			if source == "terraform_depends_on" {
				child.linkAll(d, source)
			} else {
				child.linkAll(d, "terraform_module_dependency")
			}
		} else if child.config != nil {
			if output, exists := child.config.Outputs[name]; exists {
				found = true
				d.expression(child, output.Expression.References, source)
				for _, ref := range output.DependsOn {
					d.resolve(child, splitAddress(ref), "terraform_depends_on")
				}
			}
		}
	}
	return found
}

func (scope *moduleScope) linkAll(d *dependencies, source string) {
	for _, instances := range scope.resources {
		for _, id := range instances {
			d.link(id, source)
		}
	}
	for _, children := range scope.children {
		for _, child := range children {
			child.linkAll(d, source)
		}
	}
}
