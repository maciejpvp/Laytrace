package pulumi

import (
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"laytrace/internal/graph"
)

type replacementPair struct {
	create, delete int
	deleteOld      *resource
	logical        bool
	ambiguous      bool
}

type physicalResource struct{ urn, id string }

func (s step) oldIdentity() physicalResource {
	return physicalResource{s.URN, s.Old.ID}
}

func replacementSteps(steps []step) map[physicalResource]replacementPair {
	pairs := make(map[physicalResource]replacementPair)
	for i, s := range steps {
		if s.Old == nil || s.Old.URN != s.URN || s.Old.ID == "" {
			continue
		}
		id := s.oldIdentity()
		pair := pairs[id]
		switch s.Op {
		case "replace":
			pair.logical = true
		case "create-replacement":
			pair.ambiguous = pair.ambiguous || pair.create != 0
			pair.create = i + 1
		case "delete-replaced":
			pair.ambiguous = pair.ambiguous || pair.delete != 0
			pair.delete, pair.deleteOld = i+1, s.Old
		default:
			continue
		}
		pairs[id] = pair
	}
	return pairs
}

func (p replacementPair) order(index int) graph.ReplacementOrder {
	if p.ambiguous || p.create == 0 || p.deleteOld == nil || p.deleteOld.RetainOnDelete {
		return ""
	}
	logical := index + 1
	switch {
	case p.delete < logical && logical < p.create:
		return graph.DeleteBeforeCreate
	case p.create < logical && logical < p.delete:
		return graph.CreateBeforeDelete
	}
	return ""
}

func (s step) replacementPaths() []string {
	var paths []string
	for path, diff := range s.DetailedDiff {
		switch diff.Kind {
		case "add-replace", "delete-replace", "update-replace":
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		paths = slices.Clone(s.ReplaceReasons)
	}
	secretProperties := make(map[string]bool)
	isSecret := func(name string) bool {
		if secret, ok := secretProperties[name]; ok {
			return secret
		}
		secret := hasSecretProperty(s.Old, name) || hasSecretProperty(s.New, name)
		secretProperties[name] = secret
		return secret
	}
	paths = slices.DeleteFunc(paths, func(path string) bool {
		root := replacementPathRoot(path)
		return root == "" || strings.ContainsFunc(path, unicode.IsControl) ||
			isSecret(root) || isSecret(path)
	})
	slices.Sort(paths)
	return slices.Compact(paths)
}

func replacementPathRoot(path string) string {
	if !strings.HasPrefix(path, `["`) {
		if end := strings.IndexAny(path, ".["); end >= 0 {
			return path[:end]
		}
		return path
	}
	// Pulumi escapes quotes in quoted keys and preserves other backslashes.
	for i := 2; i < len(path); i++ {
		if path[i] != '"' || path[i-1] == '\\' {
			continue
		}
		if i+1 < len(path) && path[i+1] == ']' && (i+2 == len(path) || strings.ContainsRune(".[", rune(path[i+2]))) {
			return strings.ReplaceAll(path[2:i], `\"`, `"`)
		}
		break
	}
	return ""
}

// A path may contain a key from within a secret value redacted by Pulumi.
func hasSecretProperty(state *resource, name string) bool {
	for _, properties := range []map[string]json.RawMessage{state.Inputs, state.Outputs} {
		if raw, ok := properties[name]; ok {
			var value any
			if json.Unmarshal(raw, &value) != nil || containsPreviewSecret(value) {
				return true
			}
		}
	}
	return false
}

func containsPreviewSecret(value any) bool {
	switch v := value.(type) {
	case string:
		return v == "[secret]"
	case []any:
		return slices.ContainsFunc(v, containsPreviewSecret)
	case map[string]any:
		for _, child := range v {
			if containsPreviewSecret(child) {
				return true
			}
		}
	}
	return false
}
