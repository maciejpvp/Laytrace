package pulumi

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

type previewResourceTagKey struct{ urn, op, oldID string }
type previewTagOutputs map[previewResourceTagKey]json.RawMessage

func previewTagKey(op, urn string, old *resource) previewResourceTagKey {
	if op == "create-replacement" {
		op = "replace"
	}
	key := previewResourceTagKey{op: op, urn: urn}
	if old != nil {
		key.oldID = old.ID
	}
	return key
}

// Keep the preview digest for topology and operation order. The event log
// supplies the proposed provider outputs that the digest can omit.
func readPreviewTagOutputs(reader io.Reader) previewTagOutputs {
	results := make(previewTagOutputs)
	decoder := json.NewDecoder(reader)
	for {
		var event struct {
			Outputs *struct {
				Metadata struct {
					Op  string    `json:"op"`
					URN string    `json:"urn"`
					Old *resource `json:"old"`
					New *resource `json:"new"`
				} `json:"metadata"`
			} `json:"resOutputsEvent"`
		}
		switch err := decoder.Decode(&event); err {
		case io.EOF:
			return results
		case nil:
		default:
			return nil
		}
		if event.Outputs == nil {
			continue
		}
		entry := event.Outputs.Metadata
		if entry.New == nil || entry.New.URN != entry.URN || !strings.HasPrefix(entry.New.Type, "aws:") {
			continue
		}
		switch entry.Op {
		case "create", "update", "replace", "create-replacement":
		default:
			continue
		}
		raw := bytes.TrimSpace(entry.New.Outputs["tagsAll"])
		if len(raw) == 0 {
			continue
		}
		key := previewTagKey(entry.Op, entry.URN, entry.Old)
		if previous, ok := results[key]; ok && !bytes.Equal(previous, raw) {
			// Conflicting outputs for the same operation are unavailable.
			raw = json.RawMessage("null")
		}
		results[key] = raw
	}
}
