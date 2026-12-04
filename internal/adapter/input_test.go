package adapter

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestAtJSONEnd(t *testing.T) {
	for _, tt := range []struct {
		name, suffix string
		wantEnd      bool
	}{
		{name: "whitespace", suffix: " \r\n\t", wantEnd: true},
		{name: "second document", suffix: " {}"},
		{name: "truncated document", suffix: " ["},
		{name: "trailing scalar", suffix: " null"},
		{name: "malformed suffix", suffix: " tru"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			decoder := json.NewDecoder(strings.NewReader("{}" + tt.suffix))
			var doc map[string]any
			if err := decoder.Decode(&doc); err != nil {
				t.Fatal(err)
			}
			if got := AtJSONEnd(decoder); got != tt.wantEnd {
				t.Fatalf("AtJSONEnd with suffix %q = %t, want %t", tt.suffix, got, tt.wantEnd)
			}
		})
	}
}

func TestSplitNamedInput(t *testing.T) {
	t.Chdir(t.TempDir())
	const input = "stack=template.json"
	isAlias := func(value string) bool { return value == "stack" }

	if alias, path, named := SplitNamedInput(input, isAlias); alias != "stack" || path != "template.json" || !named {
		t.Fatalf("split named input into %q, %q, %t", alias, path, named)
	}
	if err := os.WriteFile(input, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if alias, path, named := SplitNamedInput(input, isAlias); alias != "" || path != input || named {
		t.Fatalf("split existing path into %q, %q, %t", alias, path, named)
	}
}
