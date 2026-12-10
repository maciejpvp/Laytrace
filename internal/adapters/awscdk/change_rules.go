package awscdk

import (
	"encoding/json"
	"strings"

	"laytrace/internal/adapter"
	"laytrace/internal/changerules"
	"laytrace/internal/graph"
)

func (a Adapter) WithChangeRules(rules *changerules.Rules) adapter.Provider {
	a.changeRules = nil
	if rules != nil {
		a.changeRules = rules.WithValueFilter(func(path []string) bool {
			return len(path) == 2 && path[0] == "Tags"
		})
	}
	return a
}

func changedNodesByStack(nodes []graph.Node, retained map[string]bool) map[string][]*graph.Node {
	byStack := make(map[string][]*graph.Node)
	for i := range nodes {
		node := &nodes[i]
		if node.Change != graph.Unchanged && !retained[node.ID] {
			byStack[node.Stack] = append(byStack[node.Stack], node)
		}
	}
	return byStack
}

func (a Adapter) evaluateStackRules(report *graph.ChangeRuleReport, stack string, nodes []*graph.Node, before, after template, beforeUnavailable bool) {
	if beforeUnavailable {
		report.Skipped = append(report.Skipped, stack)
	} else {
		report.Evaluated = append(report.Evaluated, stack)
	}
	for _, node := range nodes {
		if !a.changeRules.AppliesTo(node.Type) {
			continue
		}
		old := templateSnapshot(before, node.Name)
		if beforeUnavailable {
			old.Unknown = json.RawMessage("true")
		}
		a.changeRules.Evaluate(node, report, old, templateSnapshot(after, node.Name))
	}
}

func templateSnapshot(doc template, id string) changerules.Snapshot {
	res, exists := doc.Resources[id]
	if !exists {
		return changerules.Snapshot{}
	}
	values := make(map[string]json.RawMessage, len(res.Properties))
	unknown := make(map[string]any)
	for key, value := range res.Properties {
		if tags, ok := value.([]any); key == "Tags" && ok {
			byKey := tagsByKey(tags)
			if byKey == nil {
				unknown[key] = true
				continue
			}
			if mask := changerules.UnresolvedFields(byKey, unresolvedTemplateValue); len(mask) > 0 {
				unknown[key] = mask
			}
			value = byKey
		} else if mask := changerules.UnresolvedMask(value, unresolvedTemplateValue); mask != nil {
			unknown[key] = mask
		}
		// Template properties were decoded from JSON with UseNumber.
		values[key], _ = json.Marshal(value)
	}
	mask, _ := json.Marshal(unknown)
	return changerules.Snapshot{Values: values, Unknown: mask}
}

func tagsByKey(tags []any) map[string]any {
	byKey := make(map[string]any, len(tags))
	for _, tag := range tags {
		entry, _ := tag.(map[string]any)
		key, literal := entry["Key"].(string)
		value, hasValue := entry["Value"]
		if _, duplicate := byKey[key]; !literal || key == "" || !hasValue || duplicate || unresolvedTemplateValue(key) {
			return nil
		}
		byKey[key] = value
	}
	return byKey
}

func unresolvedTemplateValue(value any) bool {
	switch value := value.(type) {
	case string:
		return strings.Contains(value, "{{resolve:")
	case map[string]any:
		if len(value) == 1 {
			for key := range value {
				return key == "Ref" || strings.HasPrefix(key, "Fn::")
			}
		}
	}
	return false
}
