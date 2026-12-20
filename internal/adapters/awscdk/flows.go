package awscdk

import (
	"slices"

	"laytrace/internal/graph"
)

const (
	deliveryStream     = "AWS::KinesisFirehose::DeliveryStream"
	lambdaFunction     = "AWS::Lambda::Function"
	sqsQueue           = "AWS::SQS::Queue"
	dynamoTable        = "AWS::DynamoDB::Table"
	s3Bucket           = "AWS::S3::Bucket"
	bucketNotification = "Custom::S3BucketNotifications"
)

func (doc template) linkFlows(b *stackGraph, id string, res resource) {
	props := res.Properties
	switch res.Type {
	case "AWS::StepFunctions::StateMachine":
		for _, field := range []string{"Definition", "DefinitionString", "DefinitionSubstitutions"} {
			walkReferences(props[field], func(to, source string) {
				switch doc.Resources[to].Type {
				case lambdaFunction, "AWS::Batch::JobDefinition", "AWS::Batch::JobQueue":
					b.linkEvidence(id, to, graph.ConnectsTo, graph.Evidence{Source: source, Resource: b.ids[id],
						Property: "Properties." + field, Label: "State machine definition"})
				}
			})
		}
	case "AWS::IoT::TopicRule":
		payload, _ := props["TopicRulePayload"].(map[string]any)
		if disabled := payload["RuleDisabled"]; disabled != nil && disabled != false {
			return
		}
		actions, _ := payload["Actions"].([]any)
		for _, action := range actions {
			entry, _ := action.(map[string]any)
			firehose, _ := entry["Firehose"].(map[string]any)
			to := doc.resolve(firehose["DeliveryStreamName"], deliveryStream, "")
			b.linkEvidence(id, to, graph.Triggers, graph.Evidence{Source: "IoT action", Resource: b.ids[id],
				Property: "Properties.TopicRulePayload.Actions[].Firehose.DeliveryStreamName", Label: "IoT rule action"})
		}
	case deliveryStream:
		for _, field := range []string{"ExtendedS3DestinationConfiguration", "S3DestinationConfiguration"} {
			config, _ := props[field].(map[string]any)
			to := doc.resolve(config["BucketARN"], s3Bucket, "Arn")
			b.linkEvidence(id, to, graph.ConnectsTo, graph.Evidence{Source: "Firehose destination", Resource: b.ids[id],
				Property: "Properties." + field + ".BucketARN", Label: "S3 delivery"})
		}
	case lambdaFunction:
		env, _ := props["Environment"].(map[string]any)
		variables, _ := env["Variables"].(map[string]any)
		for name, value := range variables {
			target := doc.resolve(value, dynamoTable, "", "Arn")
			if target == "" {
				target = doc.resolve(value, s3Bucket, "", "Arn")
			}
			b.link(id, target, graph.ConnectsTo, id, "Lambda environment", "Properties.Environment.Variables."+name)
		}
	case "AWS::Lambda::EventSourceMapping":
		if enabled, ok := props["Enabled"].(bool); ok && !enabled {
			return
		}
		source := doc.resolve(props["EventSourceArn"], sqsQueue, "Arn")
		if source == "" {
			source = doc.resolve(props["EventSourceArn"], dynamoTable, "StreamArn")
		}
		function := doc.resolve(props["FunctionName"], lambdaFunction, "", "Arn")
		b.link(source, function, graph.Triggers, id, "EventSourceMapping", "Properties.EventSourceArn")
	case s3Bucket, bucketNotification:
		bucket, list, field := id, "LambdaConfigurations", "Function"
		if res.Type == bucketNotification {
			bucket = doc.resolve(props["BucketName"], s3Bucket, "")
			list, field = "LambdaFunctionConfigurations", "LambdaFunctionArn"
		}
		cfg, _ := props["NotificationConfiguration"].(map[string]any)
		targets, _ := cfg[list].([]any)
		for _, value := range targets {
			target, _ := value.(map[string]any)
			function := doc.resolve(target[field], lambdaFunction, "Arn")
			b.link(bucket, function, graph.Triggers, id, "S3 notification", "Properties.NotificationConfiguration."+list+"."+field)
		}
	}
}

// An empty attribute denotes a Ref, which resolves differently from GetAtt.
// shortcut: resolve direct intrinsics only, extend when supported integrations need composed expressions.
func (doc template) resolve(value any, expectedType string, attributes ...string) string {
	expr, _ := value.(map[string]any)
	if len(expr) != 1 {
		return ""
	}
	target, attribute := getAtt(expr["Fn::GetAtt"])
	if target == "" {
		target, _ = expr["Ref"].(string)
	}
	if doc.Resources[target].Type == expectedType && slices.Contains(attributes, attribute) {
		return target
	}
	return ""
}
