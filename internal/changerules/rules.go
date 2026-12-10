// Package changerules evaluates report rules against the fields selected by the user.
package changerules

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"laytrace/internal/graph"
)

type rule struct {
	ID           string          `json:"id"`
	Message      string          `json:"message"`
	ResourceType string          `json:"resourceType"`
	Path         []string        `json:"path"`
	Changed      json.RawMessage `json:"changed"`
	Becomes      json.RawMessage `json:"becomes"`
	Color        *string         `json:"color"`
	ShowValues   bool            `json:"showValues"`
	target       any
}

type Rules struct {
	rules      []rule
	byType     map[string][]int
	showValues func([]string) bool
}

// WithValueFilter restricts which fields can be included in the report.
func (r Rules) WithValueFilter(allow func([]string) bool) *Rules {
	r.showValues = allow
	return &r
}

func (r *Rules) AppliesTo(resourceType string) bool {
	return r != nil && len(r.byType[resourceType]) != 0
}

// TargetsField reports whether a provider needs to supply an optional field.
func (r *Rules) TargetsField(resourceTypePrefix, field string) bool {
	if r != nil {
		for _, entry := range r.rules {
			if strings.HasPrefix(entry.ResourceType, resourceTypePrefix) && entry.Path[0] == field {
				return true
			}
		}
	}
	return false
}

func Read(r io.Reader) (*Rules, error) {
	const maxSize = 1 << 20
	input := &io.LimitedReader{R: r, N: maxSize + 1}
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	rules := &Rules{byType: make(map[string][]int)}
	if err := decoder.Decode(&rules.rules); err != nil {
		return nil, fmt.Errorf("invalid change rules: %w", err)
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF || input.N == 0 || rules.rules == nil {
		return nil, errors.New("expected one change rules array of at most 1 MiB")
	}
	ids := make(map[string]bool)
	for i := range rules.rules {
		entry := &rules.rules[i]
		if err := entry.validate(); err != nil {
			return nil, fmt.Errorf("change rule %d: %w", i+1, err)
		}
		if ids[entry.ID] {
			return nil, fmt.Errorf("duplicate change rule id %q", entry.ID)
		}
		ids[entry.ID] = true
		rules.byType[entry.ResourceType] = append(rules.byType[entry.ResourceType], i)
	}
	return rules, nil
}

func (r *rule) validate() error {
	if strings.TrimSpace(r.ID) == "" || strings.TrimSpace(r.Message) == "" ||
		strings.TrimSpace(r.ResourceType) == "" || len(r.Path) == 0 {
		return errors.New("id, message, resourceType and a nonempty path are required")
	}
	for _, key := range r.Path {
		if key == "" {
			return errors.New("path keys must not be empty")
		}
	}
	if r.Color != nil {
		color := *r.Color
		if len(color) == 4 && color[0] == '#' {
			color = "#" + string([]byte{color[1], color[1], color[2], color[2], color[3], color[3]})
		}
		if !graph.ValidChangeRuleColor(color) {
			return errors.New("color must be a #RGB or #RRGGBB hex color")
		}
		*r.Color = strings.ToUpper(color)
	}
	switch {
	case bytes.Equal(r.Changed, []byte("true")) && r.Becomes == nil:
		return nil
	case r.Changed == nil && r.Becomes != nil && scalarOrMissing(r.Becomes):
		r.target = decodeValue(r.Becomes)
		return nil
	default:
		return errors.New("expected exactly one condition: changed: true or becomes with a JSON scalar")
	}
}

func (r *Rules) Report() *graph.ChangeRuleReport {
	if r == nil {
		return nil
	}
	report := &graph.ChangeRuleReport{Rules: make([]graph.ChangeRule, 0, len(r.rules))}
	for _, entry := range r.rules {
		rule := graph.ChangeRule{ID: entry.ID, Message: entry.Message, Path: entry.Path}
		if entry.Color != nil {
			rule.Color = *entry.Color
		}
		report.Rules = append(report.Rules, rule)
	}
	return report
}
