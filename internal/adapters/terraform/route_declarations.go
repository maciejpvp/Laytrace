package terraform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

type routeDeclaration struct {
	label     string
	reference string
}

type declaredRoutes map[[2]string][]routeDeclaration

// shortcut: read native HCL for local modules and literal route maps in root
// module calls. Saved plans use the evaluated values and supplied DOT graph.
type previewSources struct {
	policies map[string]string
	indexed  map[[2]string]indexedReference
	outputs  map[string]string
	routes   declaredRoutes
	locals   map[string][]string
	tasks    map[string][]taskDeclaration
}

func readPreviewSources(directory string) previewSources {
	sources := previewSources{
		policies: map[string]string{},
		indexed:  map[[2]string]indexedReference{}, outputs: map[string]string{},
		routes: declaredRoutes{}, locals: map[string][]string{}, tasks: map[string][]taskDeclaration{},
	}
	root, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return sources
	}
	root, err = filepath.Abs(root)
	if err == nil {
		// Shared local modules often live beside the environment directory.
		boundary := root
		for dir := root; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
				boundary = dir
				break
			}
		}
		sources.readModule(hclparse.NewParser(), boundary, root, root, "", map[string]bool{})
	}
	return sources
}

func (s previewSources) readModule(parser *hclparse.Parser, boundary, root, directory, scope string, ancestors map[string]bool) {
	if ancestors[directory] {
		return
	}
	ancestors[directory] = true
	defer delete(ancestors, directory)

	files, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	// Override files can replace expressions from the primary configuration.
	for _, file := range files {
		name := strings.TrimSuffix(strings.TrimSuffix(file.Name(), ".json"), ".tf")
		if !file.IsDir() && (strings.HasSuffix(file.Name(), ".tf") || strings.HasSuffix(file.Name(), ".tf.json")) &&
			(name == "override" || strings.HasSuffix(name, "_override")) {
			return
		}
	}
	localExpressions := map[string]hcl.Expression{}
	definitions := map[string]hcl.Expression{}
	for _, file := range files {
		if name := file.Name(); !strings.HasSuffix(name, ".tf") || strings.HasPrefix(name, ".") || !file.Type().IsRegular() {
			continue
		}
		file, diagnostics := parser.ParseHCLFile(filepath.Join(directory, file.Name()))
		if diagnostics.HasErrors() {
			continue
		}
		for _, block := range file.Body.(*hclsyntax.Body).Blocks {
			switch {
			case block.Type == "locals":
				for name, attribute := range block.Body.Attributes {
					key := scope + "local." + name
					localExpressions[name] = attribute.Expr
					s.locals[key] = nil
					for _, reference := range attribute.Expr.Variables() {
						s.locals[key] = append(s.locals[key], traversalAddress(reference))
					}
				}
			case block.Type == "output" && len(block.Labels) == 1:
				if attr := block.Body.Attributes["value"]; attr != nil {
					if target := keyedOutput(attr.Expr); target != "" {
						s.outputs[scope+block.Labels[0]] = target
					}
				}
			case block.Type == "data" && len(block.Labels) == 2 && cloudFrontPolicy(block.Labels[0]):
				attrs := block.Body.Attributes
				if attrs["name"] != nil && attrs["count"] == nil && attrs["for_each"] == nil {
					value, diagnostics := attrs["name"].Expr.Value(nil)
					if !diagnostics.HasErrors() && value.Type() == cty.String && value.IsKnown() && !value.IsNull() && managedPolicyName(value.AsString()) {
						s.policies[scope+"data."+strings.Join(block.Labels, ".")] = value.AsString()
					}
				}
			case block.Type == "resource" && len(block.Labels) == 2:
				address := scope + strings.Join(block.Labels, ".")
				if definition := block.Body.Attributes["definition"]; block.Labels[0] == sfnType && definition != nil {
					definitions[address] = definition.Expr
				}
				if block.Body.Attributes["for_each"] != nil || block.Body.Attributes["count"] != nil {
					for field, attr := range block.Body.Attributes {
						if ref, ok := directIndex(attr.Expr); ok {
							s.indexed[[2]string{address, field}] = ref
						}
					}
				}
			case block.Type == "module" && len(block.Labels) == 1:
				if scope == "" {
					for name, attribute := range block.Body.Attributes {
						if object, ok := attribute.Expr.(*hclsyntax.ObjectConsExpr); ok {
							key := [2]string{block.Labels[0], name}
							collectRouteDeclarations(object, "", func(route routeDeclaration) {
								s.routes[key] = append(s.routes[key], route)
							})
						}
					}
				}
				if source := block.Body.Attributes["source"]; source != nil {
					value, diagnostics := source.Expr.Value(nil)
					if !diagnostics.HasErrors() && value.Type() == cty.String && value.IsKnown() && !value.IsNull() {
						if path := value.AsString(); strings.HasPrefix(path, "./") || strings.HasPrefix(path, "../") {
							if child := projectPath(boundary, directory, path); child != "" {
								s.readModule(parser, boundary, root, child, scope+"module."+block.Labels[0]+".", ancestors)
							}
						}
					}
				}
			}
		}
	}
	for address, definition := range definitions {
		s.tasks[address] = declaredTasks(root, directory, definition, localExpressions)
	}
}

func projectPath(root, directory, path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(directory, path)
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return ""
	}
	return path
}

func collectRouteDeclarations(object *hclsyntax.ObjectConsExpr, path string, add func(routeDeclaration)) {
	for _, item := range object.Items {
		key, diagnostics := item.KeyExpr.Value(nil)
		child, ok := item.ValueExpr.(*hclsyntax.ObjectConsExpr)
		if !ok || diagnostics.HasErrors() || key.Type() != cty.String || key.IsNull() || !key.IsKnown() {
			continue
		}
		name := key.AsString()
		if method := strings.ToUpper(name); httpMethod(method) {
			routePath := path
			if routePath == "" {
				routePath = "/"
			}
			label := routeLabel(method, routePath)
			for _, field := range child.Items {
				key, diagnostics := field.KeyExpr.Value(nil)
				if diagnostics.HasErrors() || !key.RawEquals(cty.StringVal("lambda")) {
					continue
				}
				traversal, diagnostics := hcl.AbsTraversalForExpr(field.ValueExpr)
				if !diagnostics.HasErrors() && label != "" {
					add(routeDeclaration{label, traversalAddress(traversal)})
				}
			}
			continue
		}
		if name != "" {
			pathSegment := "/" + strings.TrimPrefix(name, "/")
			collectRouteDeclarations(child, path+pathSegment, add)
		} else {
			collectRouteDeclarations(child, path, add)
		}
	}
}

func traversalAddress(traversal hcl.Traversal) string {
	address := traversal.RootName()
	for _, step := range traversal[1:] {
		switch part := step.(type) {
		case hcl.TraverseAttr:
			address += "." + part.Name
		case hcl.TraverseIndex:
			switch part.Key.Type() {
			case cty.String:
				encoded, _ := json.Marshal(part.Key.AsString())
				address += "[" + string(encoded) + "]"
			case cty.Number:
				address += "[" + part.Key.AsBigFloat().Text('f', -1) + "]"
			default:
				return ""
			}
		}
	}
	return address
}
