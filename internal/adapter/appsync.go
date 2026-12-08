package adapter

import "laytrace/internal/graph"

// AppSyncNames resolves names within an API. Conflicting registrations resolve to nothing.
type AppSyncNames map[[2]string]string

func (names AppSyncNames) Add(api, name, id string) {
	key := [2]string{api, name}
	if previous, found := names[key]; found && previous != id {
		id = ""
	}
	names[key] = id
}

type appSyncTarget struct{ id, property string }

// AppSyncLinks collects resolved bindings and emits the same data-source evidence
// whether or not a resolver has supplied a more specific label for the connection.
type AppSyncLinks struct {
	targets   map[string]appSyncTarget
	described map[[2]string]bool
	link      func(from, to string, evidence graph.Evidence)
}

func NewAppSyncLinks(link func(from, to string, evidence graph.Evidence)) AppSyncLinks {
	return AppSyncLinks{map[string]appSyncTarget{}, map[[2]string]bool{}, link}
}

func (links AppSyncLinks) AddSource(source, target, property string) {
	if target != "" {
		links.targets[source] = appSyncTarget{target, property}
	}
}

func (links AppSyncLinks) LinkResolver(api, resolver, source, property, label string) {
	if target := links.targets[source].id; target != "" {
		links.described[[2]string{api, target}] = true
		links.link(api, target, graph.Evidence{
			Source: "AppSync resolver", Resource: resolver, Property: property, Label: label,
		})
	}
}

func (links AppSyncLinks) LinkSources(owners map[string]string) {
	for source, target := range links.targets {
		const kind = "AppSync data source"
		api := owners[source]
		label := ""
		if !links.described[[2]string{api, target.id}] {
			label = kind
		}
		links.link(api, target.id, graph.Evidence{
			Source: kind, Resource: source, Property: target.property, Label: label,
		})
	}
}
