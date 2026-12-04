package adapter

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"

	"laytrace/internal/cost"
	"laytrace/internal/fileio"
	"laytrace/internal/graph"
)

// ReadInputs opens provider inputs and closes them after the graph is built.
func (a *Adapter) ReadInputs(inputs []string, inventory *cost.Inventory, outputs ...os.FileInfo) (graph.Graph, error) {
	var opened []*os.File
	defer func() {
		for _, in := range opened {
			in.Close()
		}
	}()
	return a.provider.ReadInputs(inputs, func(path string) (io.Reader, error) {
		in, info, err := fileio.OpenRegular(path)
		if errors.Is(err, fileio.ErrNotRegular) {
			return nil, errors.New("input must be a regular file")
		}
		if err != nil {
			return nil, errors.New("cannot open input file")
		}
		opened = append(opened, in)
		for _, output := range outputs {
			if fileio.SameFile(info, output) {
				return nil, errors.New("input and output must be different files")
			}
		}
		return in, nil
	}, inventory)
}

// AtJSONEnd checks for end of input after the provider's JSON document.
func AtJSONEnd(decoder *json.Decoder) bool {
	_, err := decoder.Token()
	return err == io.EOF
}

// SplitNamedInput recognizes alias=path when input is not itself an existing path.
func SplitNamedInput(input string, isAlias func(string) bool) (alias, path string, named bool) {
	alias, path, named = strings.Cut(input, "=")
	if named && isAlias(alias) && !fileio.Exists(input) {
		return alias, path, true
	}
	return "", input, false
}
