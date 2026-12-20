package terraform

import (
	"encoding/json"
	"strings"
	"testing"

	"laytrace/internal/graph"
)

func TestAWSFlowUsesIntegrationFields(t *testing.T) {
	const plan = `{
	  "format_version":"1.2",
	  "configuration":{"root_module":{"module_calls":{"ordering":{"module":{"outputs":{
	    "ready":{"expression":{"constant_value":true},"depends_on":["aws_lambda_function.wait"]}
	  }}}},"resources":[
	    {"address":"aws_api_gateway_rest_api.shop","depends_on":["aws_lambda_function.other"],
	     "expressions":{"body":{"references":["local.openapi","module.ordering.ready","module.ordering"]}}},
	    {"address":"aws_sfn_state_machine.checkout",
	     "expressions":{"definition":{"references":["aws_lambda_function.handler.arn","aws_lambda_function.handler"]}}},
	    {"address":"aws_cloudwatch_event_target.stripe",
	     "expressions":{"rule":{"references":["aws_cloudwatch_event_rule.stripe"]},"arn":{"references":["aws_lambda_function.handler"]}}},
	    {"address":"aws_cloudfront_distribution.shop",
	     "expressions":{"origin":[{"domain_name":{"references":["aws_api_gateway_rest_api.shop"]}}]}},
	    {"address":"aws_lambda_function.handler",
	     "expressions":{"environment":[{"variables":{"references":["aws_dynamodb_table.orders"]}}]}},
	    {"address":"aws_cognito_user_pool.users",
	     "expressions":{"lambda_config":[{"pre_sign_up":{"references":["aws_lambda_function.handler"]}}]}}
	  ]}},
	  "planned_values":{"root_module":{"resources":[
	    {"address":"aws_api_gateway_rest_api.shop","mode":"managed","type":"aws_api_gateway_rest_api","name":"shop"},
	    {"address":"aws_sfn_state_machine.checkout","mode":"managed","type":"aws_sfn_state_machine","name":"checkout"},
	    {"address":"aws_cloudwatch_event_target.stripe","mode":"managed","type":"aws_cloudwatch_event_target","name":"stripe"},
	    {"address":"aws_cloudwatch_event_rule.stripe","mode":"managed","type":"aws_cloudwatch_event_rule","name":"stripe"},
	    {"address":"aws_cloudfront_distribution.shop","mode":"managed","type":"aws_cloudfront_distribution","name":"shop"},
	    {"address":"aws_lambda_function.handler","mode":"managed","type":"aws_lambda_function","name":"handler"},
	    {"address":"aws_lambda_function.other","mode":"managed","type":"aws_lambda_function","name":"other"},
	    {"address":"aws_dynamodb_table.orders","mode":"managed","type":"aws_dynamodb_table","name":"orders"},
	    {"address":"aws_cognito_user_pool.users","mode":"managed","type":"aws_cognito_user_pool","name":"users"}
	  ],"child_modules":[{"address":"module.ordering","resources":[
	    {"address":"module.ordering.aws_lambda_function.wait","mode":"managed","type":"aws_lambda_function","name":"wait"}
	  ]}]}}
	}`
	const dot = `digraph {
	  "[root] local.openapi (expand)" -> "[root] aws_lambda_function.handler (expand)"
	}`
	g, err := read(strings.NewReader(plan), strings.NewReader(dot))
	if err != nil {
		t.Fatal(err)
	}
	nodes := map[string]string{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n.Type + "." + n.Name
	}
	type flow struct {
		from, to, property string
		kind               graph.Kind
	}
	want := map[flow]bool{
		{apiType + ".shop", lambdaType + ".handler", "body", graph.ConnectsTo}:                    true,
		{sfnType + ".checkout", lambdaType + ".handler", "definition", graph.ConnectsTo}:          true,
		{ruleType + ".stripe", lambdaType + ".handler", "rule + arn", graph.Triggers}:             true,
		{"aws_cloudfront_distribution.shop", apiType + ".shop", "origin", graph.ConnectsTo}:       true,
		{lambdaType + ".handler", "aws_dynamodb_table.orders", "environment", graph.ConnectsTo}:   true,
		{"aws_cognito_user_pool.users", lambdaType + ".handler", "lambda_config", graph.Triggers}: true,
	}
	for _, e := range g.Edges {
		if e.Kind == graph.DependsOn {
			continue
		}
		for _, evidence := range e.Evidence {
			got := flow{nodes[e.From], nodes[e.To], evidence.Property, e.Kind}
			if e.State != "after" || !want[got] {
				t.Fatalf("unexpected flow: %+v", got)
			}
			delete(want, got)
		}
	}
	if len(want) > 0 {
		t.Fatalf("missing flows: %v", want)
	}
}

func TestEventSourceMappingUsesPlannedQueueARN(t *testing.T) {
	const queuePrefix = "arn:aws:sqs:eu-central-1:123456789012:"
	config := `{"resources":[
		{"address":"aws_lambda_event_source_mapping.mapping","expressions":{
			"event_source_arn":{"references":["aws_sqs_queue.other.arn"]}
		}}
	]}`
	g := readRoutePlan(t, config, []resource{
		plannedResource("aws_lambda_function.handler", map[string]string{"function_name": "handler"}),
		plannedResource("aws_sqs_queue.other", map[string]string{"arn": queuePrefix + "other"}),
		plannedResource("aws_sqs_queue.selected", map[string]string{"arn": queuePrefix + "selected"}),
		plannedResource("aws_lambda_event_source_mapping.mapping", map[string]string{
			"event_source_arn": queuePrefix + "selected",
			"function_name":    "handler",
		}),
	}, "", previewSources{})
	names := map[string]string{}
	for _, node := range g.Nodes {
		names[node.ID] = node.Name
	}
	var sources []string
	for _, edge := range g.Edges {
		if edge.Kind == graph.Triggers {
			sources = append(sources, names[edge.From])
		}
	}
	if len(sources) != 1 || sources[0] != "selected" {
		t.Fatalf("unexpected event sources: %v", sources)
	}
}

func TestPlannedIoTDelivery(t *testing.T) {
	bucket := plannedResource("aws_s3_bucket.data", map[string]string{"bucket": "data"})
	stream := plannedResource(firehoseType+".raw", map[string]string{"name": "delivery"})
	stream.Values["extended_s3_configuration"] = json.RawMessage(`[{"bucket_arn":"arn:aws:s3:::data"}]`)
	rule := plannedResource("aws_iot_topic_rule.device", nil)
	rule.Values["enabled"] = json.RawMessage("true")
	rule.Values["firehose"] = json.RawMessage(`[{"delivery_stream_name":"delivery"}]`)
	fn := plannedResource(lambdaType+".read", nil)
	fn.Values["environment"] = json.RawMessage(`[{"variables":{"BUCKET":"data"}}]`)
	fn.Sensitive = map[string]json.RawMessage{"environment": json.RawMessage(`[{"variables":{"BUCKET":true}}]`)}
	resources := []resource{bucket, stream, rule, fn}
	g := readRoutePlan(t, "{}", resources, "", previewSources{})
	names := map[string]string{}
	for _, node := range g.Nodes {
		names[node.ID] = node.Name
	}
	got := map[string]graph.Kind{}
	for _, edge := range g.Edges {
		got[names[edge.From]+" → "+names[edge.To]] = edge.Kind
	}
	if len(g.Edges) != 2 || got["device → delivery"] != graph.Triggers || got["delivery → data"] != graph.ConnectsTo {
		t.Fatalf("unexpected flows %v", got)
	}
	rule.Values["enabled"] = json.RawMessage("false")
	if g = readRoutePlan(t, "{}", resources, "", previewSources{}); len(g.Edges) != 1 {
		t.Fatalf("disabled rule links %v", g.Edges)
	}
}
