package terraform

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"laytrace/internal/graph"
)

func TestPlanGraphResolvesLocalThroughModuleInput(t *testing.T) {
	plan, err := os.Open("../../../testdata/terraform/shop.plan.json")
	if err != nil {
		t.Fatal(err)
	}
	defer plan.Close()
	dot, err := os.Open("../../../testdata/terraform/shop.plan.dot")
	if err != nil {
		t.Fatal(err)
	}
	defer dot.Close()
	g, err := read(plan, dot)
	if err != nil {
		t.Fatal(err)
	}
	if g.OmittedRelations != 0 {
		t.Fatalf("omitted %d references", g.OmittedRelations)
	}
	handler := slices.IndexFunc(g.Nodes, func(n graph.Node) bool { return n.Name == "run" })
	queue := slices.IndexFunc(g.Nodes, func(n graph.Node) bool { return n.Name == `jobs["slow"]` })
	if handler < 0 || queue < 0 {
		t.Fatal("expected the handler and the selected queue")
	}
	for _, edge := range g.Edges {
		if edge.From == g.Nodes[handler].ID && edge.To == g.Nodes[queue].ID && edge.State == "after" {
			evidence := []graph.Evidence{{Source: "terraform_plan_graph", Resource: edge.From}}
			if edge.Kind == graph.DependsOn && reflect.DeepEqual(edge.Evidence, evidence) {
				return
			}
		}
	}
	t.Fatal("missing dependency through the local value and both module inputs")
}

func TestPreviewLocalKeepsStaticInstanceSelector(t *testing.T) {
	const dot = `digraph {
		"[root] local.selected (expand)" -> "[root] aws_lambda_function.worker (expand)"
	}`
	g := readRoutePlan(t, `{"resources":[
		{"address":"aws_sfn_state_machine.workflow","expressions":{"definition":{"references":["local.selected"]}}}
	]}`, []resource{
		plannedResource("aws_sfn_state_machine.workflow", nil),
		plannedResource("aws_lambda_function.worker[0]", nil),
		plannedResource("aws_lambda_function.worker[1]", nil),
	}, dot, previewSources{locals: map[string][]string{
		"local.selected": {"aws_lambda_function.worker[0].arn"},
	}})
	names := map[string]string{}
	for _, node := range g.Nodes {
		names[node.ID] = node.Name
	}
	for _, edge := range g.Edges {
		if names[edge.To] != "worker[0]" {
			t.Fatalf("local selected the wrong instance: %s", names[edge.To])
		}
	}
	if len(g.Edges) != 2 {
		t.Fatalf("expected a dependency and a flow to the same worker, got %v", g.Edges)
	}
}

func TestReadLocalDependencies(t *testing.T) {
	const dot = `digraph {
  "[root] module.db.local.alias (expand)" -> "[root] module.db.module.table.output.id (expand)"
  "[root] module.db.local.alias (expand)" -> "[root] module.db.aws_s3_bucket.bucket[\"key\"] (expand)"
  "[root] module.db.local.alias (expand)" -> "[root] module.db.local.constant (expand)"
  "[root] module.db.local.alias (expand)" -> "[root] module.db (expand)"
}`
	want := map[string][]string{
		"module.db.local.alias":    {"module.table.id", `aws_s3_bucket.bucket["key"]`, "local.constant"},
		"module.db.local.constant": nil,
	}
	got, err := readLocalDependencies(strings.NewReader(dot))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected local references: %v, %v", got, err)
	}
	for _, input := range []string{"CANARY_SECRET", "digraph G {\n}", "digraph {\n", `digraph {
  "[root] local.canary (expand)" -> "\iCANARY_SECRET"
}`} {
		_, err := readLocalDependencies(strings.NewReader(input))
		if err == nil || strings.Contains(err.Error(), "CANARY_SECRET") {
			t.Fatalf("unexpected graph error: %v", err)
		}
	}
}

func TestIndexedPreviewReferences(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"/.git", "/env", "/api"} {
		if err := os.Mkdir(dir+path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range map[string]string{
		"/env/main.tf": `module "api" { source = "../api" }`,
		"/api/main.tf": `
resource "aws_apigatewayv2_integration" "fn" {
  for_each = var.routes
  integration_uri = module.operation[each.key].invoke
}
resource "aws_apigatewayv2_route" "fn" {
  for_each = var.routes
  target = "integrations/${aws_apigatewayv2_integration.fn[each.key].id}"
}
resource "terraform_data" "copy" {
  count = 2
  input = terraform_data.source[count.index].output
}
`,
	} {
		if err := os.WriteFile(dir+path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	config := `{"module_calls":{"api":{"module":{"module_calls":{"operation":{"module":{"outputs":{
		"invoke":{"expression":{"references":["aws_lambda_function.fn.invoke_arn"]}}
	}}}},"resources":[
		{"address":"aws_apigatewayv2_integration.fn","expressions":{"api_id":{"references":["aws_apigatewayv2_api.api.id"]},"integration_uri":{"references":["module.operation","each.key"]}}},
		{"address":"aws_apigatewayv2_route.fn","expressions":{"api_id":{"references":["aws_apigatewayv2_api.api.id"]},"target":{"references":["aws_apigatewayv2_integration.fn","each.key"]}}},
		{"address":"terraform_data.copy","expressions":{"input":{"references":["terraform_data.source","count.index"]}}}
	]}}}}`
	resources := []resource{plannedResource("module.api.aws_apigatewayv2_api.api", nil)}
	for i, key := range []string{"a", "b"} {
		index := `["` + key + `"]`
		number := []string{"[0]", "[1]"}[i]
		resources = append(resources,
			plannedResource("module.api.aws_apigatewayv2_route.fn"+index, map[string]string{"route_key": "GET /" + key}),
			plannedResource("module.api.aws_apigatewayv2_integration.fn"+index, nil),
			plannedResource("module.api.module.operation"+index+".aws_lambda_function.fn", map[string]string{"function_name": key}),
			plannedResource("module.api.module.operation"+index+".aws_iam_role.fn", nil),
			plannedResource("module.api.terraform_data.source"+number, nil),
			plannedResource("module.api.terraform_data.copy"+number, nil))
	}
	sources := readPreviewSources(dir + "/env")
	t.Run("symlinked working directory", func(t *testing.T) {
		alias := t.TempDir() + "/repo"
		if err := os.Symlink(dir, alias); err != nil {
			t.Skip(err)
		}
		t.Chdir(alias + "/env")
		if !reflect.DeepEqual(readPreviewSources("."), sources) {
			t.Fatal("reading through a symlink changed the sibling module references")
		}
	})
	g := readRoutePlan(t, config, resources, "digraph {\n}", sources)
	want := map[string][]string{"api → a": {"GET /a"}, "api → b": {"GET /b"}}
	if got := endpointLabels(g); !reflect.DeepEqual(got, want) || len(g.Edges) != 12 || g.OmittedRelations != 0 {
		t.Fatalf("routes %v, %d links, %d omitted", got, len(g.Edges), g.OmittedRelations)
	}
}

func TestSavedPlanDeviceReferencesRequireUniqueNames(t *testing.T) {
	config := `{"resources":[{"address":"aws_iot_policy.device","expressions":{"name":{"references":["aws_iot_thing.device","each.key"]}}}]}`
	for _, name := range []string{"other", "same"} {
		g := readRoutePlan(t, config, []resource{
			plannedResource(`aws_iot_thing.device["a"]`, map[string]string{"name": "same"}),
			plannedResource(`aws_iot_thing.device["b"]`, map[string]string{"name": name}),
			plannedResource(`aws_iot_policy.device["a"]`, map[string]string{"name": "same"}),
		}, "", previewSources{})
		want := 1
		if name == "same" {
			want = 2
		}
		if len(g.Edges) != want {
			t.Fatalf("got %d dependencies, want %d", len(g.Edges), want)
		}
	}
}

func TestKeyedOutputPreservesExplicitDependencies(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/lake", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/main.tf", []byte(`module "lake" { source = "./lake" }
resource "terraform_data" "copy" {
  for_each = toset(["data", "other"])
  input = module.lake.buckets[each.key]
}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/lake/main.tf", []byte(`output "buckets" { value = {for k,b in aws_s3_bucket.lake : k => b.bucket} }`), 0600); err != nil {
		t.Fatal(err)
	}
	const config = `{"module_calls":{"lake":{"module":{"outputs":{"buckets":{
		"expression":{"references":["aws_s3_bucket.lake"]},"depends_on":["terraform_data.ready"]}}}}},
		"resources":[
			{"address":"terraform_data.copy","expressions":{"input":{"references":["module.lake.buckets","module.lake","each.key"]}}},
			{"address":"aws_lambda_function.fn","expressions":{"environment":{"references":["module.lake.buckets.data","module.lake.buckets","module.lake"]}}}]}`
	g := readRoutePlan(t, config, []resource{
		plannedResource("aws_lambda_function.fn", nil),
		plannedResource(`terraform_data.copy["data"]`, nil),
		plannedResource(`terraform_data.copy["other"]`, nil),
		plannedResource("module.lake.terraform_data.ready", nil),
		plannedResource(`module.lake.aws_s3_bucket.lake["data"]`, map[string]string{"bucket": "data"}),
		plannedResource(`module.lake.aws_s3_bucket.lake["other"]`, map[string]string{"bucket": "other"}),
	}, "digraph {\n}", readPreviewSources(dir))
	if len(g.Edges) != 7 || g.OmittedRelations != 0 {
		t.Fatalf("unexpected links %v", g.Edges)
	}
	names := map[string]string{}
	for _, n := range g.Nodes {
		names[n.ID] = n.Name
	}
	want := map[string]string{"fn": "data", `copy["data"]`: "data", `copy["other"]`: "other"}
	for _, e := range g.Edges {
		from, to := names[e.From], names[e.To]
		if to == "ready" && e.Kind == graph.DependsOn {
			continue
		}
		if want[from] != to {
			t.Fatalf("unexpected %s link from %s to %s", e.Kind, from, to)
		}
	}
}

func TestCloudFrontPolicyLookups(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/frontend", 0700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		"/main.tf": `module "frontend" { source = "./frontend" }`,
		"/frontend/main.tf": `data "aws_cloudfront_cache_policy" "off" { name = "Managed-CachingDisabled" }
data "aws_cloudfront_cache_policy" "disabled" {
  count = 0
  name = "Managed-CachingOptimized"
}`,
	} {
		if err := os.WriteFile(dir+path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const config = `{"module_calls":{"frontend":{"module":{"resources":[
		{"address":"data.aws_cloudfront_origin_request_policy.api"},
		{"address":"data.aws_cloudfront_cache_policy.disabled","count_expression":{"constant_value":0}},
		{"address":"aws_cloudfront_distribution.site","expressions":{"ordered_cache_behavior":[
			{"cache_policy_id":{"references":["data.aws_cloudfront_cache_policy.off.id"]}},
			{"cache_policy_id":{"references":["data.aws_cloudfront_cache_policy.assets.id"]}},
			{"origin_request_policy_id":{"references":["data.aws_cloudfront_origin_request_policy.api.id"]}},
			{"cache_policy_id":{"references":["data.aws_cloudfront_cache_policy.disabled.id"]}},
			{"cache_policy_id":{"references":["data.aws_cloudfront_cache_policy.missing.id"]}}
		]}}
	]}}}}`
	var resources []resource
	for _, prefix := range []string{"module.frontend[0].", "module.frontend[1]."} {
		resources = append(resources,
			plannedResource(prefix+"aws_cloudfront_distribution.site", nil),
			plannedResource(prefix+"data.aws_cloudfront_cache_policy.assets", map[string]string{"name": "Managed-CachingOptimized"}))
	}
	g := readRoutePlan(t, config, resources, "digraph {\n}", readPreviewSources(dir))
	if g.OmittedRelations != 4 || len(g.Nodes) != 8 || len(g.Edges) != 6 {
		t.Fatalf("unexpected policy resolution: %+v", g)
	}
	nodes := map[string]graph.Node{}
	for _, node := range g.Nodes {
		nodes[node.ID] = node
	}
	for _, edge := range g.Edges {
		from, to := nodes[edge.From], nodes[edge.To]
		if from.Stack != to.Stack || from.Name != "site" || to.Change != graph.Unchanged ||
			!slices.Contains([]string{"data.Managed-CachingDisabled", "data.Managed-CachingOptimized", "data.api"}, to.Name) {
			t.Fatalf("wrong policy dependency: %+v -> %+v", from, to)
		}
	}
}
