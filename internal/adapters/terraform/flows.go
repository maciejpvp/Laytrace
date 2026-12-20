package terraform

import (
	"regexp"
	"slices"
	"strings"

	"laytrace/internal/graph"
)

const (
	firehoseType = "aws_kinesis_firehose_delivery_stream"
	lambdaType   = "aws_lambda_function"
	apiType      = "aws_api_gateway_rest_api"
	v2APIType    = "aws_apigatewayv2_api"
	sfnType      = "aws_sfn_state_machine"
	s3Type       = "aws_s3_bucket"
	ruleType     = "aws_cloudwatch_event_rule"
	busType      = "aws_cloudwatch_event_bus"
)

var bucketARN = regexp.MustCompile(`^arn:[a-z0-9-]+:s3:::([^:/]+)$`)

type flowResource struct {
	resource
	config configResource
	scope  *moduleScope
}

type awsFlows struct {
	resources map[string]flowResource
	values    map[[3]string][]string
	locals    map[string][]string
	sources   previewSources
	links     *planLinks
	v2Routes  map[string]bool
}

func (a awsFlows) indexValues() {
	for id, res := range a.resources {
		for _, field := range []string{"id", "arn", "stream_arn", "root_resource_id", "function_name", "name", "bucket"} {
			value := res.value(field)
			if res.Type == lambdaType && field == "arn" && value == "" {
				value = functionReference(res.value("invoke_arn"))
			}
			if value != "" {
				key := [3]string{res.Type, field, value}
				a.values[key] = append(a.values[key], id)
			}
		}
	}
}

func (a awsFlows) identified(resourceType, field, value string) []string {
	return a.values[[3]string{resourceType, field, value}]
}

func (a awsFlows) references(res flowResource, field string, visitInput func(*moduleScope, string), allowed ...string) []string {
	return a.expressionTargets(res.scope, res.config.Expressions[field], visitInput, allowed...)
}

func (a awsFlows) expressionTargets(scope *moduleScope, groups referenceGroups, visitInput func(*moduleScope, string), allowed ...string) []string {
	var result []string
	d := newDependencies(a.locals, func(to, source string) {
		if (source == "terraform_reference" || source == "terraform_plan_graph") &&
			slices.Contains(allowed, a.resources[to].Type) && !slices.Contains(result, to) {
			result = append(result, to)
		}
	})
	d.visitInput = visitInput
	for _, refs := range groups {
		d.expression(scope, refs, "terraform_reference")
	}
	return result
}

// Prefer the evaluated identifier when Terraform knows it. References still
// identify bindings whose IDs or ARNs will only be assigned on apply.
func (a awsFlows) resolve(res flowResource, field, targetField, targetType string) string {
	value := res.value(field)
	if matches := a.identified(targetType, targetField, value); len(matches) > 0 {
		return single(matches)
	}
	target := single(a.references(res, field, nil, targetType))
	if known := a.resources[target].value(targetField); value != "" && known != "" && value != known {
		return ""
	}
	return target
}

func single(ids []string) string {
	if len(ids) == 1 {
		return ids[0]
	}
	return ""
}

func (a awsFlows) edge(id, from, to string, kind graph.Kind, property, label, details string) {
	a.links.addEdge(from, to, "after", kind, graph.Evidence{
		Source: "terraform_aws_rule", Resource: id, Property: property, Label: label, Details: details,
	})
}

func (a awsFlows) link(id string) {
	res := a.resources[id]
	targets := func(field string, allowed ...string) []string {
		return a.references(res, field, nil, allowed...)
	}
	link := func(from, to string, kind graph.Kind, property, label string) {
		a.edge(id, from, to, kind, property, label, "")
	}
	connect := func(field, label string, kinds ...string) {
		for _, to := range targets(field, kinds...) {
			link(id, to, graph.ConnectsTo, field, label)
		}
	}
	switch res.Type {
	case "aws_iot_topic_rule":
		if string(res.Values["enabled"]) != "true" || res.sensitive("enabled") {
			return
		}
		for _, action := range res.blocks("firehose") {
			name, _ := action["delivery_stream_name"].(string)
			to := single(a.identified(firehoseType, "name", name))
			if name == "" {
				to = single(targets("firehose", firehoseType))
			}
			link(id, to, graph.Triggers, "firehose.delivery_stream_name", "IoT rule action")
		}
	case firehoseType:
		for _, field := range []string{"extended_s3_configuration", "s3_configuration"} {
			for _, config := range res.blocks(field) {
				arn, _ := config["bucket_arn"].(string)
				matches := a.identified(s3Type, "arn", arn)
				if arn == "" {
					matches = targets(field, s3Type)
				} else if len(matches) == 0 {
					if bucket := bucketARN.FindStringSubmatch(arn); bucket != nil {
						matches = a.identified(s3Type, "bucket", bucket[1])
					}
				}
				to := single(matches)
				link(id, to, graph.ConnectsTo, field+".bucket_arn", "S3 delivery")
			}
		}
	case "aws_apigatewayv2_authorizer":
		from := a.resolve(res, "api_id", "id", v2APIType)
		for _, to := range targets("jwt_configuration", "aws_cognito_user_pool") {
			link(from, to, graph.ConnectsTo, "jwt_configuration", "JWT issuer")
		}
	case apiType, v2APIType:
		a.linkAPIBody(id, res)
	case "aws_api_gateway_integration":
		a.linkRESTIntegration(id, res)
	case "aws_apigatewayv2_route":
		a.linkV2Route(id, res)
	case "aws_apigatewayv2_integration":
		// If route resources are available, their evidence replaces this fallback.
		if !a.v2Routes[id] {
			link(a.resolve(res, "api_id", "id", v2APIType), a.lambdaTarget(res, "integration_uri"),
				graph.ConnectsTo, "api_id + integration_uri", "Lambda integration")
		}
	case "aws_cloudfront_distribution":
		connect("origin", "CloudFront origin", apiType, v2APIType, s3Type)
	case sfnType:
		a.linkStateMachine(id, res)
	case lambdaType:
		connect("environment", "Lambda environment", "aws_dynamodb_table", s3Type, sfnType, "aws_sqs_queue", "aws_sns_topic", busType)
		if len(targets("environment", s3Type)) == 0 {
			for _, env := range res.blocks("environment") {
				variables, _ := env["variables"].(map[string]any)
				for _, field := range []string{"BUCKET", "MEDIA_BUCKET", "BUCKET_NAME", "S3_BUCKET"} {
					name, _ := variables[field].(string)
					to := single(a.identified(s3Type, "bucket", name))
					link(id, to, graph.ConnectsTo, "environment.variables."+field, "Lambda environment")
				}
			}
		}
	case "aws_lambda_event_source_mapping":
		if string(res.Values["enabled"]) == "false" {
			return
		}
		from := a.eventSource(res)
		link(from, a.lambdaTarget(res, "function_name"), graph.Triggers, "event_source_arn + function_name", "Event source mapping")
	case "aws_sns_topic_subscription":
		if protocol := res.value("protocol"); protocol != "" && protocol != "lambda" {
			return
		}
		link(a.resolve(res, "topic_arn", "arn", "aws_sns_topic"), a.lambdaTarget(res, "endpoint"),
			graph.Triggers, "topic_arn + endpoint", "SNS subscription")
	case "aws_cognito_user_pool":
		for _, to := range targets("lambda_config", lambdaType) {
			link(id, to, graph.Triggers, "lambda_config", "Cognito trigger")
		}
	case ruleType:
		for _, from := range targets("event_bus_name", busType) {
			link(from, id, graph.ConnectsTo, "event_bus_name", "EventBridge rule")
		}
	case "aws_cloudwatch_event_target":
		from := targets("rule", ruleType)
		to := targets("arn", lambdaType, sfnType, "aws_sqs_queue", "aws_sns_topic")
		link(single(from), single(to), graph.Triggers, "rule + arn", "EventBridge target")
	}
}

func (a awsFlows) eventSource(res flowResource) string {
	field := "event_source_arn"
	value := res.value(field)
	if value == "" {
		return single(a.references(res, field, nil, "aws_dynamodb_table", "aws_sqs_queue", "aws_kinesis_stream"))
	}
	parts := strings.SplitN(value, ":", 6)
	if len(parts) != 6 || parts[0] != "arn" {
		return ""
	}
	switch parts[2] {
	case "dynamodb":
		return a.resolve(res, field, "stream_arn", "aws_dynamodb_table")
	case "sqs":
		return a.resolve(res, field, "arn", "aws_sqs_queue")
	case "kinesis":
		return a.resolve(res, field, "arn", "aws_kinesis_stream")
	}
	return ""
}

func (r resource) blocks(field string) []map[string]any {
	value, _ := r.maskedValue(field, nil, nil)
	items, _ := value.([]any)
	var blocks []map[string]any
	for _, item := range items {
		if block, ok := item.(map[string]any); ok {
			blocks = append(blocks, block)
		}
	}
	return blocks
}
