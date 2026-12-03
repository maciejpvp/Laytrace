package terraform

// Each entry maps Terraform attributes to the inputs of an existing AWS model.
var terraformCostModels = map[string]struct{ kind, fields string }{
	"aws_lambda_function":                       {"AWS::Lambda::Function", "function_name architectures memory_size:memorySize package_type:packageType ephemeral_storage snap_start capacity_provider_config:capacityProviderConfig durable_config:durableConfig"},
	"aws_lambda_provisioned_concurrency_config": {"aws:lambda/provisionedConcurrencyConfig:ProvisionedConcurrencyConfig", "function_name provisioned_concurrent_executions:provisionedConcurrentExecutions"},
	"aws_api_gateway_rest_api":                  {"AWS::ApiGateway::RestApi", ""},
	"aws_api_gateway_stage":                     {"AWS::ApiGateway::Stage", "cache_cluster_enabled:cacheClusterEnabled cache_cluster_size:cacheClusterSize"},
	"aws_apigatewayv2_api":                      {"AWS::ApiGatewayV2::Api", "protocol_type:protocolType"},
	"aws_appsync_graphql_api":                   {"AWS::AppSync::GraphQLApi", ""},
	"aws_appsync_api":                           {"AWS::AppSync::Api", ""},
	"aws_appsync_api_cache":                     {"AWS::AppSync::ApiCache", "type"},
	"aws_dynamodb_table":                        {"AWS::DynamoDB::Table", "billing_mode:billingMode table_class:tableClass read_capacity:readCapacity write_capacity:writeCapacity global_secondary_index replica"},
	"aws_s3_bucket":                             {"AWS::S3::Bucket", ""},
	"aws_cloudwatch_log_group":                  {"AWS::Logs::LogGroup", ""},
	"aws_cognito_user_pool":                     {"AWS::Cognito::UserPool", ""},
	"aws_sqs_queue":                             {"AWS::SQS::Queue", "fifo_queue:fifoQueue"},
	"aws_sns_topic":                             {"AWS::SNS::Topic", "fifo_topic:fifoTopic"},
	"aws_sns_topic_subscription":                {"AWS::SNS::Subscription", "protocol"},
	"aws_cloudwatch_event_bus":                  {"AWS::Events::EventBus", ""},
	"aws_cloudwatch_event_rule":                 {"AWS::Events::Rule", "event_bus_name:eventBusName schedule_expression:scheduleExpression"},
	"aws_scheduler_schedule":                    {"AWS::Scheduler::Schedule", ""},
	"aws_instance":                              {"AWS::EC2::Instance", "instance_type:instanceType tenancy platform platform_details:platformDetails launch_template:launchTemplate instance_market_options:instanceMarketOptions root_block_device ebs_block_device associate_public_ip_address:associatePublicIpAddress"},
	"aws_ebs_volume":                            {"AWS::EC2::Volume", "type size iops throughput"},
	"aws_nat_gateway":                           {"AWS::EC2::NatGateway", "availability_mode:availabilityMode"},
	"aws_eip":                                   {"AWS::EC2::EIP", ""},
	"aws_db_instance":                           {"AWS::RDS::DBInstance", "instance_class:instanceClass engine multi_az:multiAz cluster_identifier:clusterIdentifier storage_type:storageType allocated_storage:allocatedStorage iops storage_throughput:storageThroughput publicly_accessible:publiclyAccessible"},
	"aws_lb":                                    {"AWS::ElasticLoadBalancingV2::LoadBalancer", "load_balancer_type:loadBalancerType internal minimum_load_balancer_capacity"},
	"aws_alb":                                   {"AWS::ElasticLoadBalancingV2::LoadBalancer", "load_balancer_type:loadBalancerType internal minimum_load_balancer_capacity"},
	"aws_vpc":                                   {"AWS::EC2::VPC", ""},
	"aws_subnet":                                {"AWS::EC2::Subnet", ""},
	"aws_internet_gateway":                      {"AWS::EC2::InternetGateway", ""},
	"aws_route_table":                           {"AWS::EC2::RouteTable", ""},
	"aws_route":                                 {"AWS::EC2::Route", ""},
	"aws_route_table_association":               {"AWS::EC2::SubnetRouteTableAssociation", ""},
	"aws_security_group":                        {"AWS::EC2::SecurityGroup", ""},
	"aws_security_group_rule":                   {"AWS::EC2::SecurityGroupIngress", ""},
	"aws_vpc_security_group_ingress_rule":       {"AWS::EC2::SecurityGroupIngress", ""},
	"aws_vpc_security_group_egress_rule":        {"AWS::EC2::SecurityGroupEgress", ""},
	"aws_network_acl":                           {"AWS::EC2::NetworkAcl", ""},
	"aws_network_acl_rule":                      {"AWS::EC2::NetworkAclEntry", ""},
	"aws_network_acl_association":               {"AWS::EC2::SubnetNetworkAclAssociation", ""},
	"aws_eip_association":                       {"AWS::EC2::EIPAssociation", ""},
	"aws_volume_attachment":                     {"AWS::EC2::VolumeAttachment", ""},
	"aws_lambda_permission":                     {"AWS::Lambda::Permission", ""},
	"aws_lambda_alias":                          {"AWS::Lambda::Alias", ""},
	"aws_api_gateway_deployment":                {"AWS::ApiGateway::Deployment", ""},
	"aws_api_gateway_method":                    {"AWS::ApiGateway::Method", ""},
	"aws_api_gateway_integration":               {"aws:apigateway/integration:Integration", ""},
	"aws_api_gateway_resource":                  {"AWS::ApiGateway::Resource", ""},
	"aws_api_gateway_model":                     {"AWS::ApiGateway::Model", ""},
	"aws_apigatewayv2_stage":                    {"AWS::ApiGatewayV2::Stage", ""},
	"aws_apigatewayv2_deployment":               {"AWS::ApiGatewayV2::Deployment", ""},
	"aws_apigatewayv2_integration":              {"AWS::ApiGatewayV2::Integration", ""},
	"aws_apigatewayv2_route":                    {"AWS::ApiGatewayV2::Route", ""},
	"aws_appsync_datasource":                    {"AWS::AppSync::DataSource", ""},
	"aws_appsync_resolver":                      {"AWS::AppSync::Resolver", ""},
	"aws_appsync_function":                      {"AWS::AppSync::FunctionConfiguration", ""},
	"aws_appsync_api_key":                       {"AWS::AppSync::ApiKey", ""},
	"aws_s3_bucket_notification":                {"Custom::S3BucketNotifications", ""},
	"aws_s3_bucket_policy":                      {"AWS::S3::BucketPolicy", ""},
	"aws_sqs_queue_policy":                      {"AWS::SQS::QueuePolicy", ""},
	"aws_sns_topic_policy":                      {"AWS::SNS::TopicPolicy", ""},
	"aws_lb_listener":                           {"AWS::ElasticLoadBalancingV2::Listener", ""},
	"aws_lb_listener_rule":                      {"AWS::ElasticLoadBalancingV2::ListenerRule", ""},
	"aws_lb_target_group":                       {"AWS::ElasticLoadBalancingV2::TargetGroup", ""},
	"aws_lb_target_group_attachment":            {"aws:lb/targetGroupAttachment:TargetGroupAttachment", ""},
	"aws_db_subnet_group":                       {"AWS::RDS::DBSubnetGroup", ""},
	"aws_db_parameter_group":                    {"AWS::RDS::DBParameterGroup", ""},
	"aws_db_option_group":                       {"AWS::RDS::OptionGroup", ""},
}

func normalizeTerraformCostFields(kind string, fields map[string]any) {
	switch kind {
	case "aws_lambda_function":
		terraformCostBlock(fields, "ephemeral_storage", "ephemeralStorage", false, map[string]string{"size": "size"})
		terraformCostBlock(fields, "snap_start", "snapStart", false, map[string]string{"apply_on": "applyOn"})
	case "aws_dynamodb_table":
		capacity := map[string]string{"read_capacity": "readCapacity", "write_capacity": "writeCapacity"}
		terraformCostBlock(fields, "global_secondary_index", "globalSecondaryIndexes", true, capacity)
		terraformCostBlock(fields, "replica", "replicas", true, nil)
	case "aws_instance":
		volume := map[string]string{"volume_type": "volumeType", "volume_size": "volumeSize", "iops": "iops", "throughput": "throughput"}
		terraformCostBlock(fields, "root_block_device", "rootBlockDevice", false, volume)
		terraformCostBlock(fields, "ebs_block_device", "ebsBlockDevices", true, volume)
		if fields["platformDetails"] == nil && fields["platform"] != "windows" {
			fields["platformDetails"] = nil
		}
	case "aws_db_instance":
		if fields["clusterIdentifier"] == "" {
			delete(fields, "clusterIdentifier")
		}
	case "aws_cloudwatch_event_rule":
		if fields["scheduleExpression"] == "" {
			delete(fields, "scheduleExpression")
		}
	case "aws_lb", "aws_alb":
		terraformCostBlock(fields, "minimum_load_balancer_capacity", "minimumLoadBalancerCapacity", false, map[string]string{"capacity_units": "capacityUnits"})
	}
	// The contents of these blocks are irrelevant to pricing. Only their presence matters.
	for _, key := range []string{"capacity_provider_config", "capacityProviderConfig", "durable_config", "durableConfig", "launch_template", "launchTemplate", "instance_market_options", "instanceMarketOptions"} {
		if items, ok := fields[key].([]any); ok && len(items) == 0 {
			delete(fields, key)
		} else if fields[key] != nil {
			fields[key] = true
		}
	}
}

func terraformCostBlock(fields map[string]any, source, target string, multiple bool, members map[string]string) {
	value, exists := fields[source]
	delete(fields, source)
	if !exists {
		return
	}
	items, valid := value.([]any)
	switch {
	case !valid || (!multiple && len(items) > 1):
		fields[target] = nil
	case len(items) == 0:
	case multiple:
		for i, item := range items {
			items[i] = terraformCostObject(item, members)
		}
		fields[target] = items
	default:
		fields[target] = terraformCostObject(items[0], members)
	}
}

func terraformCostObject(value any, members map[string]string) map[string]any {
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	result := make(map[string]any)
	for key, alias := range members {
		if value, ok := object[key]; ok {
			result[key] = value
			result[alias] = value
		}
	}
	return result
}
