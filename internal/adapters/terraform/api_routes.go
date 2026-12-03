package terraform

import (
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"laytrace/internal/graph"
)

func httpMethod(method string) bool {
	switch method {
	case "ANY", "DELETE", "GET", "HEAD", "OPTIONS", "PATCH", "POST", "PUT", "TRACE":
		return true
	}
	return false
}

var apiPath = regexp.MustCompile(`^/[A-Za-z0-9._~/{+}:%-]{0,255}$`)

const apiRouteSource = "terraform_api_route"

func (a awsFlows) apiRoute(id, api, target, property, label, details string) {
	a.links.addEdge(api, target, "after", graph.Triggers, graph.Evidence{
		Source: apiRouteSource, Resource: id, Property: property, Label: label, Details: details,
	})
}

func routeLabel(method, path string) string {
	method = strings.ToUpper(method)
	if !httpMethod(method) || !apiPath.MatchString(path) {
		return ""
	}
	return method + " " + path
}

var lambdaARN = regexp.MustCompile(`^arn:[a-z0-9-]+:lambda:[a-z0-9-]+:[0-9]{12}:function:([A-Za-z0-9_-]+)(:[A-Za-z0-9_$-]+)?$`)
var lambdaInvokeURI = regexp.MustCompile(`^arn:[a-z0-9-]+:apigateway:[a-z0-9-]+:lambda:path//?2015-03-31/functions/(.+)/invocations$`)

func (a awsFlows) lambdaByValue(value string) string {
	value = functionReference(value)
	if arn := lambdaARN.FindStringSubmatch(value); arn != nil {
		return single(a.identified(lambdaType, "arn", strings.TrimSuffix(value, arn[2])))
	}
	if displayName.MatchString(value) {
		return single(a.identified(lambdaType, "function_name", value))
	}
	return ""
}

func functionReference(value string) string {
	if match := lambdaInvokeURI.FindStringSubmatch(value); match != nil {
		return match[1]
	}
	return value
}

func (a awsFlows) lambdaTarget(res flowResource, field string) string {
	value := res.value(field)
	if value != "" && field != "function_name" && !lambdaARN.MatchString(functionReference(value)) {
		return ""
	}
	if target := a.lambdaByValue(value); target != "" {
		return target
	}
	target := single(a.references(res, field, nil, lambdaType))
	candidate := a.resources[target]
	if arn := lambdaARN.FindStringSubmatch(functionReference(value)); arn != nil {
		known := candidate.value("arn")
		if known == "" {
			known = functionReference(candidate.value("invoke_arn"))
		}
		if known != "" && known != strings.TrimSuffix(arn[0], arn[2]) {
			return ""
		}
	} else if known := candidate.value("function_name"); value != "" && known != "" && known != value {
		return ""
	}
	return target
}

func (a awsFlows) linkAPIBody(id string, res flowResource) {
	type integration struct {
		URI string `yaml:"uri"`
		Ref string `yaml:"$ref"`
	}
	type operation struct {
		Integration integration `yaml:"x-amazon-apigateway-integration"`
	}
	type scheme struct {
		Authorizer struct {
			URI          string   `yaml:"authorizerUri"`
			ProviderARNs []string `yaml:"providerARNs"`
		} `yaml:"x-amazon-apigateway-authorizer"`
	}
	var spec struct {
		Paths               map[string]map[string]yaml.Node `yaml:"paths"`
		SecurityDefinitions map[string]scheme               `yaml:"securityDefinitions"`
		Components          struct {
			SecuritySchemes map[string]scheme      `yaml:"securitySchemes"`
			Integrations    map[string]integration `yaml:"x-amazon-apigateway-integrations"`
		} `yaml:"components"`
	}
	if body := res.value("body"); body != "" && yaml.Unmarshal([]byte(body), &spec) == nil {
		for path, methods := range spec.Paths {
			for method, raw := range methods {
				if method == "x-amazon-apigateway-any-method" {
					method = "ANY"
				}
				label := routeLabel(method, path)
				var op operation
				if label == "" || raw.Decode(&op) != nil {
					continue
				}
				uri := op.Integration.URI
				if ref, ok := strings.CutPrefix(op.Integration.Ref, "#/components/x-amazon-apigateway-integrations/"); ok {
					uri = spec.Components.Integrations[ref].URI
				}
				if lambdaARN.MatchString(functionReference(uri)) {
					a.apiRoute(id, id, a.lambdaByValue(uri), "body.paths", label, "")
				}
			}
		}
		for _, schemes := range []map[string]scheme{spec.SecurityDefinitions, spec.Components.SecuritySchemes} {
			for _, scheme := range schemes {
				if lambdaInvokeURI.MatchString(scheme.Authorizer.URI) {
					a.edge(id, id, a.lambdaByValue(scheme.Authorizer.URI), graph.Triggers, "body.securitySchemes", "Lambda authorizer", "")
				}
				for _, arn := range scheme.Authorizer.ProviderARNs {
					to := single(a.identified("aws_cognito_user_pool", "arn", arn))
					a.edge(id, id, to, graph.ConnectsTo, "body.securitySchemes", "Cognito authorizer", "")
				}
			}
		}
		return
	}

	type declaration struct{ property, label string }
	declared := map[string][]declaration{}
	input := func(scope *moduleScope, name string) {
		if scope.parent.parent != nil || res.sensitive("body") {
			return
		}
		parts := moduleParts(splitAddress(scope.address))
		for _, route := range a.sources.routes[[2]string{parts[1].name, name}] {
			matches := a.expressionTargets(scope.parent, referenceGroups{{route.reference}}, nil, lambdaType)
			if to := single(matches); to != "" {
				declared[to] = append(declared[to], declaration{"body ← " + name, route.label})
			}
		}
	}
	for _, to := range a.references(res, "body", input, lambdaType, "aws_cognito_user_pool") {
		if len(declared[to]) == 0 {
			a.edge(id, id, to, graph.ConnectsTo, "body", "API definition reference", "Route unavailable in plan")
		}
		for _, route := range declared[to] {
			a.apiRoute(id, id, to, route.property, route.label, "Declared in Terraform · OpenAPI body unavailable in plan")
		}
	}
}

func (a awsFlows) linkRESTIntegration(id string, res flowResource) {
	api := a.resolve(res, "rest_api_id", "id", apiType)
	target := a.lambdaTarget(res, "uri")
	if api == "" || target == "" {
		return
	}
	resource := a.resolve(res, "resource_id", "id", "aws_api_gateway_resource")
	path := a.restPath(resource, api, map[string]bool{})
	if resource == "" && a.resolve(res, "resource_id", "root_resource_id", apiType) == api {
		path = "/"
	}
	method := res.value("http_method")
	if method == "" {
		related := a.references(res, "http_method", nil, "aws_api_gateway_method")
		method = a.resources[single(related)].value("http_method")
	}
	if label := routeLabel(method, path); label != "" {
		a.apiRoute(id, api, target, "rest_api_id + resource_id + http_method + uri", label, "")
	} else {
		a.edge(id, api, target, graph.ConnectsTo, "rest_api_id + uri", "Lambda integration", "Route unavailable in plan")
	}
}

func (a awsFlows) restPath(id, api string, seen map[string]bool) string {
	if id == "" || seen[id] {
		return ""
	}
	seen[id] = true
	res := a.resources[id]
	if a.resolve(res, "rest_api_id", "id", apiType) != api {
		return ""
	}
	if path := res.value("path"); path != "" {
		return path
	}
	part := res.value("path_part")
	if part == "" {
		return ""
	}
	parent := a.resolve(res, "parent_id", "id", "aws_api_gateway_resource")
	base := a.restPath(parent, api, seen)
	if parent == "" && a.resolve(res, "parent_id", "root_resource_id", apiType) == api {
		base = "/"
	}
	if base == "" {
		return ""
	}
	return strings.TrimSuffix(base, "/") + "/" + part
}

func (a awsFlows) v2Integration(route flowResource) string {
	target := single(a.references(route, "target", nil, "aws_apigatewayv2_integration"))
	if known := route.value("target"); known != "" {
		value, ok := strings.CutPrefix(known, "integrations/")
		if !ok || value == "" {
			return ""
		}
		api := a.resolve(route, "api_id", "id", v2APIType)
		if api != "" {
			var matches []string
			for _, id := range a.identified("aws_apigatewayv2_integration", "id", value) {
				if a.resolve(a.resources[id], "api_id", "id", v2APIType) == api {
					matches = append(matches, id)
				}
			}
			if len(matches) > 0 {
				return single(matches)
			}
		}
		if id := a.resources[target].value("id"); id != "" && id != value {
			return ""
		}
	}
	return target
}

func (a awsFlows) linkV2Route(id string, route flowResource) {
	integration := a.resources[a.v2Integration(route)]
	api := a.resolve(route, "api_id", "id", v2APIType)
	if api == "" || a.resolve(integration, "api_id", "id", v2APIType) != api {
		return
	}
	key := route.value("route_key")
	method, path, _ := strings.Cut(key, " ")
	label := routeLabel(method, path)
	if key == "$default" || key == "$connect" || key == "$disconnect" {
		label = key
	}
	if label == "" {
		a.edge(id, api, a.lambdaTarget(integration, "integration_uri"), graph.ConnectsTo,
			"route_key + target + integration_uri", "Lambda integration", "Route unavailable in plan")
		return
	}
	a.apiRoute(id, api, a.lambdaTarget(integration, "integration_uri"), "route_key + target + integration_uri", label, "")
}
