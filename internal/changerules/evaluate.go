package changerules

import (
	"bytes"
	"encoding/json"
	"math/big"
	"reflect"
	"strings"

	"laytrace/internal/graph"
)

type Snapshot struct {
	Values         map[string]json.RawMessage
	Partial        bool // Only fields present in Values are known.
	Sensitive      json.RawMessage
	StateSensitive map[string]json.RawMessage
	Unknown        json.RawMessage
}

func (r *Rules) Evaluate(node *graph.Node, report *graph.ChangeRuleReport, before, after Snapshot) {
	indices := r.byType[node.Type]
	if len(indices) == 0 {
		return
	}
	beforeSensitive, beforeUnknown := decodeValue(before.Sensitive), decodeValue(before.Unknown)
	afterSensitive, afterUnknown := decodeValue(after.Sensitive), decodeValue(after.Unknown)
	for _, index := range indices {
		entry := r.rules[index]
		if (!before.hasFieldState(entry.Path[0]) && node.Change != graph.Create) ||
			(!after.hasFieldState(entry.Path[0]) && node.Change != graph.Delete) {
			report.Rules[index].Unavailable++
			node.ChangeRuleUnavailable = append(node.ChangeRuleUnavailable, entry.ID)
			continue
		}
		old, oldMasked := before.lookup(entry.Path, beforeSensitive, beforeUnknown)
		next, nextMasked := after.lookup(entry.Path, afterSensitive, afterUnknown)
		if oldMasked || nextMasked {
			report.Rules[index].Unavailable++
			node.ChangeRuleUnavailable = append(node.ChangeRuleUnavailable, entry.ID)
			continue
		}
		oldValue, nextValue := decodeValue(old), decodeValue(next)
		if (old == nil) == (next == nil) && reflect.DeepEqual(oldValue, nextValue) {
			continue
		}
		if entry.Becomes == nil || (next != nil && reflect.DeepEqual(nextValue, entry.target)) {
			node.ChangeRuleMatches = append(node.ChangeRuleMatches, entry.ID)
			if entry.ShowValues && (r.showValues == nil || r.showValues(entry.Path)) &&
				scalarOrMissing(old) && scalarOrMissing(next) {
				if node.ChangeRuleValues == nil {
					node.ChangeRuleValues = make(map[string]graph.ChangeRuleValues)
				}
				node.ChangeRuleValues[entry.ID] = graph.ChangeRuleValues{Before: string(old), After: string(next)}
			}
		}
	}
}

func (s Snapshot) hasFieldState(key string) bool {
	if s.Partial {
		_, present := s.Values[key]
		return present
	}
	return s.Values != nil
}

func scalarOrMissing(value json.RawMessage) bool {
	return len(value) == 0 || (value[0] != '{' && value[0] != '[')
}

func (s Snapshot) lookup(path []string, sensitive, unknown any) (json.RawMessage, bool) {
	values := s.Values
	stateSensitive := decodeValue(s.StateSensitive[path[0]])
	var value json.RawMessage
	for i, key := range path {
		if sensitive == true || unknown == true {
			return nil, true
		}
		sensitive, unknown = maskKey(sensitive, key), maskKey(unknown, key)
		if i > 0 {
			stateSensitive = maskKey(stateSensitive, key)
		}
		if stateSensitive == true {
			return nil, true
		}
		value = values[key]
		if i+1 < len(path) {
			values = nil
			if len(value) != 0 && value[0] == '{' {
				_ = json.Unmarshal(value, &values)
			}
		}
	}
	return value, masked(sensitive) || masked(unknown) || masked(stateSensitive)
}

// UnresolvedMask marks unavailable values while keeping unrelated object keys readable.
func UnresolvedMask(value any, unresolved func(any) bool) any {
	if unresolved(value) {
		return true
	}
	switch value := value.(type) {
	case map[string]any:
		if fields := UnresolvedFields(value, unresolved); len(fields) != 0 {
			return fields
		}
	case []any:
		for _, child := range value {
			if UnresolvedMask(child, unresolved) != nil {
				return true
			}
		}
	}
	return nil
}

func UnresolvedFields(values map[string]any, unresolved func(any) bool) map[string]any {
	var fields map[string]any
	for key, value := range values {
		if mask := UnresolvedMask(value, unresolved); mask != nil {
			if fields == nil {
				fields = make(map[string]any)
			}
			fields[key] = mask
		}
	}
	return fields
}

func maskKey(mask any, key string) any {
	if object, ok := mask.(map[string]any); ok {
		return object[key]
	}
	return masked(mask)
}

func masked(mask any) bool {
	switch value := mask.(type) {
	case nil:
		return false
	case bool:
		return value
	case map[string]any:
		for _, child := range value {
			if masked(child) {
				return true
			}
		}
	case []any:
		for _, child := range value {
			if masked(child) {
				return true
			}
		}
	default:
		return true
	}
	return false
}

func decodeValue(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	_ = decoder.Decode(&value)
	return normalizeNumbers(value)
}

func normalizeNumbers(value any) any {
	switch value := value.(type) {
	case json.Number:
		return normalizeNumber(value)
	case map[string]any:
		for key, child := range value {
			value[key] = normalizeNumbers(child)
		}
	case []any:
		for i, child := range value {
			value[i] = normalizeNumbers(child)
		}
	}
	return value
}

// Keep comparisons exact without expanding large decimal exponents.
func normalizeNumber(value json.Number) json.Number {
	digits, exponent, _ := strings.Cut(strings.ToLower(string(value)), "e")
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "-", digits[1:]
	}
	whole, fraction, _ := strings.Cut(digits, ".")
	digits = strings.TrimLeft(whole+fraction, "0")
	if digits == "" {
		return "0"
	}
	significant := strings.TrimRight(digits, "0")
	var power big.Int
	if exponent != "" {
		power.SetString(exponent, 10)
	}
	power.Add(&power, big.NewInt(int64(len(digits)-len(significant)-len(fraction))))
	return json.Number(sign + significant + "e" + power.String())
}
