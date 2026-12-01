package terraform

import (
	"slices"

	"laytrace/internal/graph"
)

const (
	lambdaType = "aws_lambda_function"
	apiType    = "aws_api_gateway_rest_api"
	v2APIType  = "aws_apigatewayv2_api"
	sfnType    = "aws_sfn_state_machine"
	s3Type     = "aws_s3_bucket"
	ruleType   = "aws_cloudwatch_event_rule"
	busType    = "aws_cloudwatch_event_bus"
)

// Use only references from the field that configures the integration.
func linkAWSFlows(id string, types map[string]string, config configResource, scope *moduleScope, locals map[string][]string, links *planLinks) {
	targets := func(field string, allowed ...string) []string {
		groups := config.Expressions[field]
		if len(groups) == 0 {
			return nil
		}
		var result []string
		d := newDependencies(locals, func(to, source string) {
			if (source == "terraform_reference" || source == "terraform_plan_graph") &&
				slices.Contains(allowed, types[to]) && !slices.Contains(result, to) {
				result = append(result, to)
			}
		})
		for _, refs := range groups {
			d.expression(scope, refs, "terraform_reference")
		}
		return result
	}
	link := func(from, to string, kind graph.Kind, property, label string) {
		links.addEdge(from, to, "after", kind, graph.Evidence{
			Source: "terraform_aws_rule", Resource: id, Property: property, Label: label,
		})
	}
	connect := func(field, label string, kinds ...string) {
		for _, to := range targets(field, kinds...) {
			link(id, to, graph.ConnectsTo, field, label)
		}
	}
	integration := func(sourceField, uriField, sourceType string) {
		from := targets(sourceField, sourceType)
		to := targets(uriField, lambdaType)
		if len(from) == 1 && len(to) == 1 {
			link(from[0], to[0], graph.ConnectsTo, sourceField+" + "+uriField, "Lambda integration")
		}
	}
	switch types[id] {
	case apiType:
		connect("body", "API definition", lambdaType, "aws_cognito_user_pool")
	case "aws_api_gateway_integration":
		integration("rest_api_id", "uri", apiType)
	case "aws_apigatewayv2_integration":
		integration("api_id", "integration_uri", v2APIType)
	case "aws_cloudfront_distribution":
		connect("origin", "CloudFront origin", apiType, v2APIType, s3Type)
	case sfnType:
		connect("definition", "State machine definition", lambdaType)
	case lambdaType:
		connect("environment", "Lambda environment", "aws_dynamodb_table", s3Type, sfnType)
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
		if len(from) == 1 && len(to) == 1 {
			link(from[0], to[0], graph.Triggers, "rule + arn", "EventBridge target")
		}
	}
}
