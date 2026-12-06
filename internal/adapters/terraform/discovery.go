package terraform

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/zclconf/go-cty/cty"

	"laytrace/internal/fileio"
)

// RootDirectories filters out Terraform directories referenced by other candidates.
func RootDirectories(directories []string) ([]string, error) {
	children := map[string]bool{}
	for _, directory := range directories {
		sources, err := moduleSources(directory)
		if err != nil {
			return nil, err
		}
		for _, source := range sources {
			if strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../") {
				source = filepath.Join(directory, source)
			} else if !filepath.IsAbs(source) {
				continue
			}
			if path, err := filepath.EvalSymlinks(source); err == nil && path != directory {
				children[path] = true
			}
		}
	}
	roots := []string{}
	for _, directory := range directories {
		if !children[directory] {
			roots = append(roots, directory)
		}
	}
	return roots, nil
}

func moduleSources(directory string) (map[string]string, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	var files, overrides []string
	for _, entry := range entries {
		name := entry.Name()
		if !configurationFilename(name) {
			continue
		}
		if _, err := fileio.StatRegular(filepath.Join(directory, name)); err != nil {
			continue
		}
		stem := strings.TrimSuffix(strings.TrimSuffix(name, ".json"), ".tf")
		if stem == "override" || strings.HasSuffix(stem, "_override") {
			overrides = append(overrides, name)
		} else {
			files = append(files, name)
		}
	}

	parser := hclparse.NewParser()
	modules := &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{{Type: "module", LabelNames: []string{"name"}}}}
	source := &hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "source"}}}
	result := map[string]string{}
	for _, name := range append(files, overrides...) {
		path := filepath.Join(directory, name)
		parse := parser.ParseHCLFile
		if strings.HasSuffix(name, ".tf.json") {
			parse = parser.ParseJSONFile
		}
		file, diagnostics := parse(path)
		if diagnostics.HasErrors() {
			continue
		}
		content, _, _ := file.Body.PartialContent(modules)
		for _, block := range content.Blocks {
			body, _, _ := block.Body.PartialContent(source)
			if attr := body.Attributes["source"]; attr != nil {
				// shortcut: infer literal sources without running Terraform, evaluate const inputs if needed.
				value, diagnostics := attr.Expr.Value(nil)
				if diagnostics.HasErrors() || value.Type() != cty.String || !value.IsKnown() || value.IsNull() {
					delete(result, block.Labels[0])
					continue
				}
				result[block.Labels[0]] = value.AsString()
			}
		}
	}
	return result, nil
}
