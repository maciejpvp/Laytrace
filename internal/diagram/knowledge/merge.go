package knowledge

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"laytrace/internal/diagram"
)

type Publication struct {
	Revision  string   `json:"revision,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	Warning   string   `json:"warning,omitempty"`
}

type record = map[string]any

// Index validated records without losing the candidate's array order or optional fields.
func records(data []byte) map[string]record {
	if data == nil {
		return nil
	}
	var root record
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if decoder.Decode(&root) != nil {
		return nil
	}
	out := map[string]record{"document": root}
	for _, kind := range []string{"node", "connection", "workflow", "view"} {
		for _, item := range root[kind+"s"].([]any) {
			entry := item.(record)
			out[kind+":"+entry["id"].(string)] = entry
		}
	}
	return out
}

func fingerprints(id string, r record) map[string]string {
	fields := map[string]string{}
	for key, v := range r {
		if id == "document" && (key == "nodes" || key == "connections" || key == "workflows" || key == "views") {
			continue
		}
		fields[key] = hashJSON(v)
	}
	return fields
}

// A moved source needs continuity beyond the spelling of a resource name.
func (s *snapshot) sameIdentity(a, b record, protectEdits bool) bool {
	if prior, ok := a["identifiers"].([]any); ok && len(prior) > 0 {
		current, _ := b["identifiers"].([]any)
		ids := make(map[any]bool, len(current))
		for _, id := range current {
			ids[id] = true
		}
		if !slices.ContainsFunc(prior, func(id any) bool { return ids[id] }) {
			return false
		}
		protectEdits = false
	}
	old, _ := a["evidence"].([]any)
	next, _ := b["evidence"].([]any)
	if len(old) == 0 {
		return true
	}
	type source struct{ file, symbol string }
	paths, removed := map[source]bool{}, map[source]bool{}
	hasSymbol, changed := false, false
	for _, e := range old {
		prev := e.(record)["file"].(string)
		symbol, _ := e.(record)["symbol"].(string)
		hasSymbol = hasSymbol || symbol != ""
		paths[source{prev, symbol}] = true
		hash, _, _ := strings.Cut(s.old.Files[prev], ":")
		if missing(s.current.Files[prev]) && !missing(s.old.Files[prev]) {
			removed[source{hash, symbol}] = true
		} else if current, _, _ := strings.Cut(s.current.Files[prev], ":"); current != hash {
			changed = true
		}
	}
	// A path alone cannot carry manual annotations across a rewrite.
	if protectEdits && !hasSymbol && changed {
		return false
	}
	for _, f := range next {
		now := f.(record)["file"].(string)
		// Once a symbol is known, a shared file alone cannot establish continuity.
		var symbol string
		if hasSymbol {
			symbol, _ = f.(record)["symbol"].(string)
			if symbol == "" {
				continue
			}
		}
		hash, _, _ := strings.Cut(s.current.Files[now], ":")
		if paths[source{now, symbol}] || missing(s.old.Files[now]) && removed[source{hash, symbol}] {
			return true
		}
	}
	return false
}

func missing(hash string) bool { return hash == "" || strings.HasPrefix(hash, "missing:") }

func (s *snapshot) merge(candidate []byte) ([]byte, []string) {
	existing, next := records(s.raw), records(candidate)
	if s.old.Version == 0 && existing != nil && hashJSON(existing["document"]) != hashJSON(next["document"]) {
		return nil, []string{"missing-base"}
	}
	if s.deleted {
		return nil, []string{"missing-definition"}
	}
	s.current.Fields = map[string]map[string]string{}
	var conflicts []string
	overridden := false
	for id, r := range existing {
		if next[id] == nil && !maps.Equal(fingerprints(id, r), s.old.Fields[id]) {
			conflicts = append(conflicts, id)
		}
	}
	for id, r := range next {
		base := s.old.Fields[id]
		old := existing[id]
		fresh := fingerprints(id, r)
		s.current.Fields[id] = fresh
		if old == nil {
			if base != nil {
				conflicts = append(conflicts, id)
			}
			continue
		}
		user := fingerprints(id, old)
		if base == nil {
			if !maps.Equal(user, fresh) {
				conflicts = append(conflicts, id)
			}
			continue
		}
		rerouted := strings.HasPrefix(id, "connection:") && (fresh["from"] != base["from"] || fresh["to"] != base["to"])
		carryEdits := false
		fields := maps.Clone(base)
		maps.Copy(fields, user)
		for field := range fields {
			if user[field] == base[field] {
				continue
			}
			// A reviewed candidate must explicitly confirm edits to behavior or evidence.
			switch field {
			case "name", "title", "description", "role", "responsibility", "responsibilities", "groups", "sections", "label", "icon", "primary", "primaryPath", "defaultView":
			default:
				if fresh[field] != user[field] {
					conflicts = append(conflicts, id+"."+field)
				}
				continue
			}
			// A previous override remains protected even if copied into a later candidate.
			if fresh[field] != user[field] && (rerouted || fresh[field] != base[field]) {
				conflicts = append(conflicts, id+"."+field)
				continue
			}
			carryEdits = carryEdits || fresh[field] != user[field]
			if user[field] == "" {
				delete(r, field)
			} else {
				r[field] = old[field]
			}
			if base[field] == "" {
				delete(fresh, field)
			} else {
				fresh[field] = base[field]
			}
		}
		if !s.sameIdentity(old, r, carryEdits) {
			conflicts = append(conflicts, id+".evidence")
		}
		overridden = overridden || carryEdits
	}
	if len(conflicts) > 0 {
		slices.Sort(conflicts)
		return nil, conflicts
	}
	if hashJSON(existing["document"]) == hashJSON(next["document"]) {
		return s.raw, nil
	}
	if !overridden {
		return candidate, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(next["document"]); err != nil {
		return nil, []string{"encoding"}
	}
	if buf.Len() > diagram.MaxBytes {
		var compact bytes.Buffer
		if err := json.Compact(&compact, buf.Bytes()); err != nil {
			return nil, []string{"encoding"}
		}
		return compact.Bytes(), nil
	}
	return buf.Bytes(), nil
}

func (p *Project) Publish(path, revision string) (Publication, error) {
	var result Publication
	dir, err := p.storage(false)
	if err != nil {
		return result, err
	}
	defer dir.Close()
	local, err := dir.OpenRoot("local")
	if err != nil {
		return result, err
	}
	defer local.Close()
	if err := local.Mkdir("publish.lock", 0700); err != nil {
		return result, errors.New("cannot acquire local publication lock")
	}
	defer local.Remove("publish.lock")
	s, err := p.scan(dir, path)
	if err != nil {
		return result, err
	}
	if s.candidate == nil || revision == "" || s.Revision != revision {
		return result, errors.New("stale or incomplete review; run knowledge check --candidate FILE again")
	}
	merged, conflicts := s.merge(s.candidate)
	if len(conflicts) > 0 {
		return Publication{Conflicts: conflicts}, errors.New("manual review required; shared file preserved")
	}
	c, err := catalog(merged)
	if err != nil {
		return result, errors.New("merged architecture failed validation; shared file preserved")
	}
	for file := range index(c).owners {
		if missing(s.current.Files[file]) {
			return result, errors.New("unverified evidence in candidate")
		}
	}
	changed := !bytes.Equal(s.raw, merged)
	if changed && s.raw != nil {
		if err := replace(local, "previous-"+digest(s.raw)+".json", s.raw); err != nil {
			return result, errors.New("cannot preserve prior architecture")
		}
	}
	// Recheck evidence before consent and user edits, since inventory can take time.
	if current, err := p.scan(dir, path); err != nil || current.Revision != revision {
		return result, errors.New("review changed during publication")
	}
	latest, err := Status(p.root)
	if err != nil || latest.Preference != "enabled" || latest.root != p.root {
		return result, errors.New("knowledge consent changed")
	}
	if err := p.local(dir, false); err != nil {
		return result, err
	}
	current, err := read(filepath.Join(dir.Name(), shared), diagram.MaxBytes)
	if (s.raw == nil && !errors.Is(err, os.ErrNotExist)) || (s.raw != nil && (err != nil || !bytes.Equal(current, s.raw))) {
		return result, errors.New("shared architecture changed during publication")
	}
	if changed {
		if err := replace(dir, shared, merged); err != nil {
			return result, err
		}
	}
	m := s.current
	m.Definition = digest(merged)
	m.Checksum = hashJSON(m)
	data, _ := json.Marshal(m)
	result.Revision = m.Definition
	if len(data) > maxCache || replace(local, "manifest.json", data) != nil {
		result.Warning = "architecture saved but local cache unavailable; revalidate before reuse"
	}
	return result, nil
}
