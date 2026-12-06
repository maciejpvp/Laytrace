package terraform

import (
	"maps"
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
	hasVariableFiles := false
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && (name == "terraform.tfvars" || name == "terraform.tfvars.json" ||
			strings.HasSuffix(name, ".auto.tfvars") || strings.HasSuffix(name, ".auto.tfvars.json")) {
			hasVariableFiles = true
		}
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
	configuration := &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{
		{Type: "module", LabelNames: []string{"name"}},
		{Type: "variable", LabelNames: []string{"name"}},
	}}
	source := &hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "source"}}}
	variable := &hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "const"}, {Name: "default"}}}
	sources := map[string]*hcl.Attribute{}
	variables := map[string]hcl.Attributes{}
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
		content, _, _ := file.Body.PartialContent(configuration)
		for _, block := range content.Blocks {
			name := block.Labels[0]
			switch block.Type {
			case "module":
				body, _, _ := block.Body.PartialContent(source)
				if attr := body.Attributes["source"]; attr != nil {
					sources[name] = attr
				}
			case "variable":
				body, _, _ := block.Body.PartialContent(variable)
				if variables[name] == nil {
					variables[name] = hcl.Attributes{}
				}
				maps.Copy(variables[name], body.Attributes)
			}
		}
	}

	defaults := map[string]cty.Value{}
	for name, attrs := range variables {
		// shortcut: use unambiguous defaults, resolve variable files and environment overrides if needed.
		if hasVariableFiles || attrs["const"] == nil || attrs["default"] == nil {
			continue
		}
		if _, set := os.LookupEnv("TF_VAR_" + name); set {
			continue
		}
		constant, diagnostics := attrs["const"].Expr.Value(nil)
		if diagnostics.HasErrors() || !constant.RawEquals(cty.True) {
			continue
		}
		value, diagnostics := attrs["default"].Expr.Value(nil)
		if !diagnostics.HasErrors() && value.Type() == cty.String && value.IsKnown() && !value.IsNull() {
			defaults[name] = value
		}
	}
	context := &hcl.EvalContext{Variables: map[string]cty.Value{"var": cty.ObjectVal(defaults)}}
	result := map[string]string{}
	for name, attr := range sources {
		value, diagnostics := attr.Expr.Value(context)
		if !diagnostics.HasErrors() && value.Type() == cty.String && value.IsKnown() && !value.IsNull() {
			result[name] = value.AsString()
		}
	}
	return result, nil
}
