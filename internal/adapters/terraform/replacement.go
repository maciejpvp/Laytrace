package terraform

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"laytrace/internal/graph"
)

var pathIdentifier = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func (entry resourceChange) describeReplacement(node *graph.Node) {
	switch {
	case entry.Change.Actions[0] == "forget":
		node.ReplacementOrder = graph.ForgetBeforeCreate
	case entry.Change.Actions[1] == "forget":
		node.ReplacementOrder = graph.CreateBeforeForget
	case entry.Change.Actions[0] == "delete":
		node.ReplacementOrder = graph.DeleteBeforeCreate
	default:
		node.ReplacementOrder = graph.CreateBeforeDelete
	}
	var beforeMask, afterMask any
	beforeErr := json.Unmarshal(entry.Change.BeforeSensitive, &beforeMask)
	afterErr := json.Unmarshal(entry.Change.AfterSensitive, &afterMask)
	if (len(entry.Change.BeforeSensitive) == 0 || beforeErr == nil) &&
		(len(entry.Change.AfterSensitive) == 0 || afterErr == nil) {
		for _, path := range entry.Change.ReplacePaths {
			if label := replacementPath(path, beforeMask, afterMask); label != "" {
				node.ReplacementPaths = append(node.ReplacementPaths, label)
			}
		}
		slices.Sort(node.ReplacementPaths)
		node.ReplacementPaths = slices.Compact(node.ReplacementPaths)
	}
	if len(node.ReplacementPaths) == 0 {
		switch entry.ActionReason {
		case "replace_because_tainted":
			node.ReplacementReason = graph.ReplacementTainted
		case "replace_by_request":
			node.ReplacementReason = graph.ReplacementRequested
		case "replace_by_triggers":
			node.ReplacementReason = graph.ReplacementTriggered
		}
	}
}

func replacementPath(raw json.RawMessage, before, after any) string {
	var steps []json.RawMessage
	if json.Unmarshal(raw, &steps) != nil {
		return ""
	}
	var label strings.Builder
	for _, step := range steps {
		if len(step) == 0 {
			return ""
		}
		if step[0] == '"' {
			var key string
			if json.Unmarshal(step, &key) != nil {
				return ""
			}
			before, after = propertyMask(before, key), propertyMask(after, key)
			if pathIdentifier.MatchString(key) {
				if label.Len() != 0 {
					label.WriteByte('.')
				}
				label.WriteString(key)
			} else {
				label.WriteString("[" + strconv.Quote(key) + "]")
			}
		} else {
			index, err := strconv.Atoi(string(step))
			if err != nil || index < 0 {
				return ""
			}
			before, after = indexMask(before, index), indexMask(after, index)
			label.WriteString("[" + strconv.Itoa(index) + "]")
		}
		if before == true || after == true {
			return ""
		}
	}
	return label.String()
}

func propertyMask(mask any, key string) any {
	if properties, ok := mask.(map[string]any); ok {
		return properties[key]
	}
	return mask
}

func indexMask(mask any, index int) any {
	if items, ok := mask.([]any); ok {
		if index < len(items) {
			return items[index]
		}
		return nil
	}
	return mask
}
