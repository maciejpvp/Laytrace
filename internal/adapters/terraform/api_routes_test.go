package terraform

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"laytrace/internal/graph"
)

func TestTerraformAPIRoutes(t *testing.T) {
	const lambdaARN = "arn:aws:lambda:eu-central-1:123456789012:function:cart"
	const uri = "arn:aws:apigateway:eu-central-1:lambda:path/2015-03-31/functions/" + lambdaARN + "/invocations"
	const poolARN = "arn:aws:cognito-idp:eu-central-1:123456789012:userpool/eu-central-1_pool"
	body := `openapi: 3.0.1
paths:
  /cart:
    get:
      x-amazon-apigateway-integration:
        uri: ` + uri + `
    options:
      x-amazon-apigateway-integration:
        type: mock
  /cart/{id}:
    delete:
      x-amazon-apigateway-integration:
        uri: ` + uri + `
  /unrelated:
    get:
      x-amazon-apigateway-integration:
        uri: ` + strings.Replace(uri, "123456789012", "123456789013", 1)
	config := `{"resources":[
		{"address":"aws_api_gateway_rest_api.openapi","expressions":{"body":{"references":["aws_lambda_function.unrelated"]}}},
		{"address":"aws_api_gateway_resource.orders","expressions":{"rest_api_id":{"references":["aws_api_gateway_rest_api.rest.id"]},"parent_id":{"references":["aws_api_gateway_rest_api.rest.root_resource_id"]}}},
		{"address":"aws_api_gateway_resource.item","expressions":{"rest_api_id":{"references":["aws_api_gateway_rest_api.rest.id"]},"parent_id":{"references":["aws_api_gateway_resource.orders.id"]}}},
		{"address":"aws_api_gateway_integration.method","expressions":{"rest_api_id":{"references":["aws_api_gateway_rest_api.rest.id"]},"resource_id":{"references":["aws_api_gateway_resource.item.id"]},"uri":{"references":["aws_lambda_function.handler.invoke_arn"]}}},
		{"address":"aws_apigatewayv2_route.external","expressions":{"target":{"references":["aws_apigatewayv2_integration.right.id"]}}}
	]}`
	resources := []resource{
		plannedResource("aws_lambda_function.handler", map[string]string{"function_name": "cart", "arn": lambdaARN, "invoke_arn": uri}),
		plannedResource("aws_lambda_function.unrelated", map[string]string{"function_name": "unrelated"}),
		plannedResource("aws_api_gateway_rest_api.openapi", map[string]string{"body": body + `
components:
  securitySchemes:
    pool:
      x-amazon-apigateway-authorizer:
        type: cognito_user_pools
        providerARNs: [` + poolARN + `]
`}),
		plannedResource("aws_cognito_user_pool.pool", map[string]string{"arn": poolARN}),
		plannedResource("aws_api_gateway_rest_api.rest", nil),
		plannedResource("aws_api_gateway_resource.orders", map[string]string{"path_part": "orders"}),
		plannedResource("aws_api_gateway_resource.item", map[string]string{"path_part": "{id}"}),
		plannedResource("aws_api_gateway_integration.method", map[string]string{"http_method": "PATCH"}),
		plannedResource("aws_apigatewayv2_api.http", map[string]string{"id": "http"}),
		plannedResource("aws_apigatewayv2_api.openapi_http", map[string]string{"body": strings.ReplaceAll(body, uri, lambdaARN)}),
		plannedResource("aws_apigatewayv2_api.other", map[string]string{"id": "other"}),
		plannedResource("aws_apigatewayv2_integration.right", map[string]string{"id": "abc", "api_id": "http", "integration_uri": uri}),
		plannedResource("aws_apigatewayv2_integration.wrong", map[string]string{"id": "abc", "api_id": "other", "integration_uri": "external"}),
		plannedResource("aws_apigatewayv2_route.cart", map[string]string{"api_id": "http", "target": "integrations/abc", "route_key": "POST /cart"}),
		plannedResource("aws_apigatewayv2_route.external", map[string]string{"api_id": "http", "target": "integrations/external", "route_key": "GET /external"}),
		plannedResource("aws_apigatewayv2_route.unknown", map[string]string{"api_id": "http", "target": "integrations/abc", "route_key": "PATCH /not shown"}),
	}
	g := readRoutePlan(t, config, resources, "", previewSources{})
	want := map[string][]string{
		"openapi → cart":      {"DELETE /cart/{id}", "GET /cart"},
		"openapi_http → cart": {"DELETE /cart/{id}", "GET /cart"},
		"rest → cart":         {"PATCH /orders/{id}"},
		"http → cart":         {"POST /cart"},
	}
	if got := endpointLabels(g); !reflect.DeepEqual(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
	var hasCognito bool
	for _, e := range g.Edges {
		for _, evidence := range e.Evidence {
			hasCognito = hasCognito || evidence.Label == "Cognito authorizer"
			if strings.Contains(evidence.Label, "123456789012") || strings.Contains(evidence.Details, "123456789012") {
				t.Fatal("Lambda ARN leaked into evidence")
			}
		}
	}
	if !hasCognito {
		t.Fatal("missing Cognito authorizer")
	}
}

func TestTerraformDeclaredRoutesThroughExternalData(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(`
module "api" {
  source = "./api"
  endpoints = {
    cart = {
      GET = { lambda = module.handlers.get }
      "{id}" = { DELETE = { lambda = module.handlers.remove } }
    }
  }
  unrelated = { cart = { POST = { lambda = module.handlers.get } } }
}
`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "api"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "api", "main.tf"), []byte(`
locals { openapi = jsonencode(local.routes) }
`), 0600); err != nil {
		t.Fatal(err)
	}
	config := `{"module_calls":{
		"handlers":{"module":{"outputs":{
			"get":{"expression":{"references":["aws_lambda_function.get.invoke_arn"]}},
			"remove":{"expression":{"references":["aws_lambda_function.remove.invoke_arn"]}}
		}}},
		"api":{"expressions":{"endpoints":{"references":["module.handlers.get","module.handlers","module.handlers.remove","module.handlers"]}},
			"module":{"resources":[
				{"address":"aws_api_gateway_rest_api.shop","expressions":{"body":{"references":["local.openapi"]}}},
				{"address":"data.external.routes","expressions":{"query":{"references":["var.endpoints"]}}}
			]}}
	}}`
	dot := `digraph {
		"[root] module.api.aws_api_gateway_rest_api.shop (expand)" -> "[root] module.api.local.openapi (expand)"
		"[root] module.api.local.routes (expand)" -> "[root] module.api.data.external.routes (expand)"
	}`
	resources := []resource{
		plannedResource("module.api.aws_api_gateway_rest_api.shop", nil),
		plannedResource("module.api.data.external.routes", nil),
		plannedResource("module.handlers.aws_lambda_function.get", nil),
		plannedResource("module.handlers.aws_lambda_function.remove", nil),
	}
	sources := readPreviewSources(dir)
	g := readRoutePlan(t, config, resources, dot, sources)
	want := map[string][]string{"shop → get": {"GET /cart"}, "shop → remove": {"DELETE /cart/{id}"}}
	if got := endpointLabels(g); !reflect.DeepEqual(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
	for _, e := range g.Edges {
		for _, evidence := range e.Evidence {
			if evidence.Source == apiRouteSource && !strings.Contains(evidence.Details, "OpenAPI body unavailable") {
				t.Fatalf("missing source qualification in %+v", evidence)
			}
		}
	}
	resources[0].Sensitive = map[string]json.RawMessage{"body": json.RawMessage("true")}
	if labels := endpointLabels(readRoutePlan(t, config, resources, dot, sources)); len(labels) != 0 {
		t.Fatalf("sensitive API body exposed route labels: %v", labels)
	}
}

func plannedResource(address string, fields map[string]string) resource {
	parts := splitAddress(address)
	local := parts[len(moduleParts(parts)):]
	mode := "managed"
	if local[0].name == "data" {
		mode, local = "data", local[1:]
	}
	values := map[string]json.RawMessage{}
	for field, value := range fields {
		values[field], _ = json.Marshal(value)
	}
	return resource{Address: address, Mode: mode, Type: local[0].name, Name: local[1].name, Values: values}
}

func readRoutePlan(t *testing.T, config string, resources []resource, dot string, sources previewSources) graph.Graph {
	t.Helper()
	data, err := json.Marshal(resources)
	if err != nil {
		t.Fatal(err)
	}
	plan := `{"format_version":"1.2","configuration":{"root_module":` + config + `},"planned_values":{"root_module":{"resources":` + string(data) + `}}}`
	var g graph.Graph
	if dot == "" {
		g, err = read(strings.NewReader(plan), nil)
	} else {
		g, err = (Adapter{}).readPlan(strings.NewReader(plan), strings.NewReader(dot), sources, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func endpointLabels(g graph.Graph) map[string][]string {
	names := map[string]string{}
	for _, node := range g.Nodes {
		names[node.ID] = node.Name
	}
	labels := map[string][]string{}
	for _, edge := range g.Edges {
		for _, proof := range edge.Evidence {
			if edge.Kind == graph.Triggers && proof.Source == apiRouteSource {
				key := names[edge.From] + " → " + names[edge.To]
				labels[key] = append(labels[key], proof.Label)
			}
		}
	}
	return labels
}

func TestTerraformStateMachineLabelsNestedLambdaTasks(t *testing.T) {
	const definition = `{
	  "StartAt":"Order",
	  "States":{"Order":{"Type":"Parallel","Branches":[{"StartAt":"Dynamic","States":{
	    "Dynamic":{"Type":"Task","Resource":"arn:aws-cn:states:::lambda:invoke","Arguments":"{% $var %}","Next":"Save Cart"},
	    "Save Cart":{"Type":"Task","Resource":"arn:aws-cn:states:::lambda:invoke","Arguments":{"FunctionName":"cart"},"End":true}
	  }}],"End":true}}
	}`
	plan := readRoutePlan(t, `{}`, []resource{
		plannedResource("aws_sfn_state_machine.checkout", map[string]string{"definition": definition}),
		plannedResource("aws_lambda_function.save", map[string]string{"function_name": "cart"}),
	}, "", previewSources{})
	if len(plan.Edges) != 1 || plan.Edges[0].Kind != graph.ConnectsTo || plan.Edges[0].Evidence[0].Label != "Task Order.Save Cart" {
		t.Fatalf("unexpected Step Functions flow: %+v", plan.Edges)
	}
}

func TestTerraformDeclaredTaskThroughTemplateBinding(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.tf"), []byte(`
locals {
  targets = { save = aws_lambda_function.cart.arn }
}
resource "aws_sfn_state_machine" "checkout" {
  definition = templatefile("${path.module}/tasks.json", { functions = local.targets })
}
`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tasks.json"), []byte(`{"States":{
	  "Save Cart":{"Type":"Task","Resource":"arn:aws:states:::lambda:invoke","Arguments":{"FunctionName":"${functions.save}"}},
	  "Incorrect":{"Type":"Task","Resource":"arn:aws:states:::lambda:invoke","Arguments":{"FunctionName":"${functions.unknown}"}}
	}}`), 0600); err != nil {
		t.Fatal(err)
	}
	g := readRoutePlan(t, `{"resources":[
		{"address":"aws_sfn_state_machine.checkout","expressions":{"definition":{"references":["local.targets"]}}}
	]}`, []resource{
		plannedResource("aws_sfn_state_machine.checkout", nil),
		plannedResource("aws_lambda_function.cart", nil),
	}, "digraph {\n}", readPreviewSources(dir))
	var labels []string
	for _, edge := range g.Edges {
		if edge.Kind == graph.ConnectsTo {
			for _, evidence := range edge.Evidence {
				labels = append(labels, evidence.Label)
			}
		}
	}
	if !reflect.DeepEqual(labels, []string{"Task Save Cart"}) {
		t.Fatalf("task labels = %v", labels)
	}
}

func TestTerraformModuleTemplateUsesRootWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	module := filepath.Join(dir, "worker")
	if err := os.Mkdir(module, 0700); err != nil {
		t.Fatal(err)
	}
	for path, contents := range map[string]string{
		"main.tf": `module "worker" { source = "./worker" }`,
		"worker/main.tf": `resource "aws_sfn_state_machine" "workflow" {
  definition = templatefile("tasks.json", { worker = aws_lambda_function.worker.arn })
}`,
		"tasks.json": `{"States":{"Process":{"Type":"Task","Resource":"${worker}"}}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	address := "module.worker.aws_sfn_state_machine.workflow"
	if got := readPreviewSources(dir).tasks[address]; !reflect.DeepEqual(got, []taskDeclaration{{"Process", "aws_lambda_function.worker.arn"}}) {
		t.Fatalf("unexpected task declarations: %v", got)
	}
	if err := os.WriteFile(filepath.Join(module, "a_override.tf"), []byte(`resource "aws_sfn_state_machine" "workflow" { definition = var.definition }`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readPreviewSources(dir).tasks[address]; len(got) != 0 {
		t.Fatalf("module override left stale task declarations: %v", got)
	}
}
