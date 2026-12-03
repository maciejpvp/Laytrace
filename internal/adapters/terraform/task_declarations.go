package terraform

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

type taskDeclaration struct {
	path      string
	reference string
}

// shortcut: read JSON templates with direct traversals in Lambda task targets.
// Terraform must evaluate templates that generate task structure dynamically.
func declaredTasks(root, directory string, definition hcl.Expression, locals map[string]hcl.Expression) []taskDeclaration {
	call, ok := definition.(*hclsyntax.FunctionCallExpr)
	if !ok || call.Name != "templatefile" || len(call.Args) != 2 {
		return nil
	}
	value, diagnostics := call.Args[0].Value(&hcl.EvalContext{
		Variables: map[string]cty.Value{"path": cty.ObjectVal(map[string]cty.Value{"module": cty.StringVal(directory)})},
	})
	if diagnostics.HasErrors() || value.Type() != cty.String || value.IsNull() || !value.IsKnown() {
		return nil
	}
	path := projectPath(root, root, value.AsString())
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	data, err := os.ReadFile(path)
	var template stateMachine
	if err != nil || json.Unmarshal(data, &template) != nil {
		return nil
	}
	var tasks []taskDeclaration
	template.lambdaTasks("", func(path, target string) {
		source, ok := strings.CutPrefix(target, "${")
		source, closed := strings.CutSuffix(source, "}")
		if !ok || !closed {
			return
		}
		expression, diagnostics := hclsyntax.ParseExpression([]byte(source), "", hcl.InitialPos)
		if diagnostics.HasErrors() {
			return
		}
		binding, diagnostics := hcl.AbsTraversalForExpr(expression)
		if diagnostics.HasErrors() {
			return
		}
		expr := objectField(call.Args[1], binding.RootName())
		for _, step := range binding[1:] {
			attr, ok := step.(hcl.TraverseAttr)
			if !ok || expr == nil {
				return
			}
			if ref, diagnostics := hcl.AbsTraversalForExpr(expr); !diagnostics.HasErrors() && ref.RootName() == "local" && len(ref) == 2 {
				if property, ok := ref[1].(hcl.TraverseAttr); ok {
					expr = locals[property.Name]
				}
			}
			expr = objectField(expr, attr.Name)
		}
		if expr != nil {
			if ref, diagnostics := hcl.AbsTraversalForExpr(expr); !diagnostics.HasErrors() {
				tasks = append(tasks, taskDeclaration{path, traversalAddress(ref)})
			}
		}
	})
	return tasks
}

func objectField(expr hcl.Expression, name string) hcl.Expression {
	if expr != nil {
		items, diagnostics := hcl.ExprMap(expr)
		if diagnostics.HasErrors() {
			return nil
		}
		for _, item := range items {
			key, diagnostics := item.Key.Value(nil)
			if !diagnostics.HasErrors() && key.RawEquals(cty.StringVal(name)) {
				return item.Value
			}
		}
	}
	return nil
}
