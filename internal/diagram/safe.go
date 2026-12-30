package diagram

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"regexp"
)

var sensitive = regexp.MustCompile(`(?i)-----BEGIN [A-Z ]*PRIVATE KEY-----|(?:password|passwd|secret|api[_-]?key|access[_-]?token|token)\s*[:=]\s*\S+|Bearer\s+[a-z0-9._~+/-]{8,}|(?:AKIA|ASIA)[A-Z0-9]{16}|eyJ[\w-]+\.[\w-]+\.[\w-]+|(?:gh[pousr]_|github_pat_|sk-live-|sk_live_|xox[baprs]-)[\w-]{8,}|://[^/\s]+:[^/\s]+@`)
var secretKey = regexp.MustCompile(`(?i)^(?:password|passwd|secret|api[_-]?key|private[_-]?key|access[_-]?token|token|client[_-]?secret)$`)

// Safe rejects recognizable credentials before publication. Review public text separately.
func Safe(data []byte) error {
	_, err := inspectJSON(data)
	return err
}

// Inspect decoded strings so JSON escapes cannot hide recognizable credentials.
func inspectJSON(data []byte) (jsontext.Pointer, error) {
	var change jsontext.Pointer
	d := jsontext.NewDecoder(bytes.NewReader(data))
	for {
		t, err := d.ReadToken()
		if err == io.EOF {
			return change, nil
		}
		if err != nil {
			if errors.Is(err, jsontext.ErrDuplicateName) {
				return "", errors.New("duplicate json member")
			}
			return "", errors.New("invalid json")
		}
		if d.StackDepth() > 32 {
			return "", errors.New("diagram nesting exceeds 32 levels")
		}
		if t.Kind() == 'n' {
			return "", fmt.Errorf("%s: null is not supported", d.StackPointer())
		}
		if t.Kind() != '"' {
			continue
		}
		ptr := d.StackPointer()
		kind, count := d.StackIndex(d.StackDepth())
		key := kind == '{' && count%2 == 1
		if key && t.String() == "change" && !one(ptr.Parent().LastToken(), "input", "output", "configuration", "errors", "request", "response") {
			change = ptr
		}
		secret := !key && secretKey.MatchString(ptr.LastToken())
		if secret && one(ptr.Parent().LastToken(), "input", "output", "request", "response") && one(t.String(), "string", "String", "JWT", "token", "AccessToken") {
			secret = false
		}
		if sensitive.MatchString(t.String()) || secret {
			if key {
				ptr = ptr.Parent()
			}
			return "", fmt.Errorf("%s: unsafe credential material", ptr)
		}
	}
}
