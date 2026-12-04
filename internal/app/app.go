// Package app runs Laytrace workflows.
package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"laytrace/internal/adapter"
	"laytrace/internal/graph"
)

type Provider struct {
	Adapter      *adapter.Adapter
	MockTopology func(context.Context, []string, string) (graph.Graph, error)
}

type App struct {
	providers map[string]Provider
	notify    func(string)
}

func New(providers map[string]Provider, notify func(string)) *App {
	if notify == nil {
		notify = func(string) {}
	}
	return &App{providers: maps.Clone(providers), notify: notify}
}

func (p Provider) available() bool {
	return p.Adapter != nil || p.MockTopology != nil
}

func (a *App) provider(name string) (Provider, error) {
	if name == "" {
		return Provider{}, errors.New("--provider is required; use --help for choices")
	}
	provider, ok := a.providers[name]
	if !ok {
		return Provider{}, errors.New("unknown --provider; use --help for choices")
	}
	if !provider.available() {
		return Provider{}, fmt.Errorf("provider %q is not implemented yet", name)
	}
	return provider, nil
}

func (a *App) ProviderHelp() string {
	choices := slices.Sorted(maps.Keys(a.providers))
	for i, name := range choices {
		if !a.providers[name].available() {
			choices[i] += " (planned)"
		}
	}
	return "Provider choices: " + strings.Join(choices, ", ") + "."
}
