package terraform

import (
	"maps"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

type indexedReference struct {
	base, selector, attribute string
}

// Plan references lose both the selector and the output name in module.fn[each.key].arn.
func directIndex(expr hclsyntax.Expression) (indexedReference, bool) {
	ref := indexedReference{}
	if wrap, ok := expr.(*hclsyntax.TemplateWrapExpr); ok {
		expr = wrap.Wrapped
	}
	if template, ok := expr.(*hclsyntax.TemplateExpr); ok {
		for _, part := range template.Parts {
			if _, literal := part.(*hclsyntax.LiteralValueExpr); !literal {
				expr = part
			}
		}
		if len(template.Variables()) != 2 {
			return ref, false
		}
	}
	if relative, ok := expr.(*hclsyntax.RelativeTraversalExpr); ok {
		for _, step := range relative.Traversal {
			attr, ok := step.(hcl.TraverseAttr)
			if !ok {
				return ref, false
			}
			ref.attribute += "." + attr.Name
		}
		expr = relative.Source
	}
	index, ok := expr.(*hclsyntax.IndexExpr)
	if !ok {
		return ref, false
	}
	base, ok := index.Collection.(*hclsyntax.ScopeTraversalExpr)
	key, direct := index.Key.(*hclsyntax.ScopeTraversalExpr)
	if !ok || !direct {
		return ref, false
	}
	if len(base.Traversal) != 2 && !(len(base.Traversal) == 3 && base.Traversal.RootName() == "module") {
		return ref, false
	}
	ref.base, ref.selector = traversalAddress(base.Traversal), traversalAddress(key.Traversal)
	if strings.HasPrefix(ref.base, "var.") || strings.HasPrefix(ref.base, "local.") {
		return ref, false
	}
	return ref, ref.selector == "each.key" || ref.selector == "count.index"
}

// Only a key-preserving map of direct resource attributes identifies an instance.
func keyedOutput(expr hclsyntax.Expression) string {
	loop, ok := expr.(*hclsyntax.ForExpr)
	if !ok || loop.CondExpr != nil || loop.Group || loop.KeyVar == "" {
		return ""
	}
	key, ok := loop.KeyExpr.(*hclsyntax.ScopeTraversalExpr)
	value, direct := loop.ValExpr.(*hclsyntax.ScopeTraversalExpr)
	base, collection := loop.CollExpr.(*hclsyntax.ScopeTraversalExpr)
	if !ok || !direct || !collection || traversalAddress(key.Traversal) != loop.KeyVar ||
		value.Traversal.RootName() != loop.ValVar || len(base.Traversal) != 2 {
		return ""
	}
	return traversalAddress(base.Traversal)
}

func (a awsFlows) instanceConfig(scope *moduleScope, config configResource, key, id string) configResource {
	if key == "" {
		return config
	}
	var selectedFields map[string]referenceGroups
	for field, groups := range config.Expressions {
		if len(groups) != 1 {
			continue
		}
		refs := groups[0]
		// Terraform includes the module prefix for module.store.buckets[each.key].
		if len(refs) == 3 && strings.HasPrefix(refs[1], "module.") && strings.HasPrefix(refs[0], refs[1]+".") {
			refs = []string{refs[0], refs[2]}
		}
		if len(refs) != 2 {
			continue
		}
		ref := a.sources.indexed[[2]string{scope.qualify(config.Address), field}]
		var selected string
		if ref.base != "" && slices.Contains(refs, ref.base) && slices.Contains(refs, ref.selector) {
			selected = ref.base + key + ref.attribute
		} else if refs[1] == "each.key" && (field == "thing" || field == "policy" || field == "name") &&
			(strings.HasPrefix(refs[0], "aws_iot_thing.") || strings.HasPrefix(refs[0], "aws_iot_policy.")) {
			// Saved plans can confirm a device binding by its unique evaluated name.
			value := a.resources[id].value(field)
			target := scope.resources[refs[0]][key]
			if value != "" && target != "" && single(a.identified(a.resources[target].Type, "name", value)) == target {
				selected = refs[0] + key
			}
		}
		if selected != "" {
			if selectedFields == nil {
				selectedFields = maps.Clone(config.Expressions)
			}
			selectedFields[field] = referenceGroups{{selected}}
		}
	}
	if selectedFields != nil {
		config.Expressions = selectedFields
	}
	return config
}
