package awscdk

import (
	"laytrace/internal/adapter"
	"laytrace/internal/graph"
)

const (
	appsyncAPI      = "AWS::AppSync::GraphQLApi"
	appsyncSource   = "AWS::AppSync::DataSource"
	appsyncFunction = "AWS::AppSync::FunctionConfiguration"
	appsyncResolver = "AWS::AppSync::Resolver"
)

func (doc template) linkAppSync(b *stackGraph) {
	owners := map[string]string{}
	sources := adapter.AppSyncNames{}
	links := adapter.NewAppSyncLinks(func(from, to string, evidence graph.Evidence) {
		evidence.Resource = b.ids[evidence.Resource]
		b.linkEvidence(from, to, graph.ConnectsTo, evidence)
	})
	for id, res := range doc.Resources {
		switch res.Type {
		case appsyncSource, appsyncFunction, appsyncResolver, "AWS::AppSync::GraphQLSchema", "AWS::AppSync::ApiKey":
		default:
			continue
		}
		api := doc.resolve(res.Properties["ApiId"], appsyncAPI, "", "ApiId")
		if api == "" {
			continue
		}
		owners[id] = api
		b.link(id, api, graph.DependsOn, id, graph.AppSyncAPISource, "Properties.ApiId")
		if res.Type == appsyncSource {
			if name, ok := res.Properties["Name"].(string); ok && name != "" {
				sources.Add(api, name, id)
			}
			target, property := doc.appSyncTarget(res.Properties)
			links.AddSource(id, target, property)
		}
	}
	dataSource := func(api string, props map[string]any) string {
		value := props["DataSourceName"]
		if name, ok := value.(string); ok {
			return sources[[2]string{api, name}]
		}
		if id := doc.resolve(value, appsyncSource, "Name"); owners[id] == api {
			return id
		}
		return ""
	}
	for id, api := range owners {
		res := doc.Resources[id]
		if res.Type != appsyncResolver {
			continue
		}
		typeName, _ := res.Properties["TypeName"].(string)
		fieldName, _ := res.Properties["FieldName"].(string)
		label := graph.AppSyncField(typeName, fieldName)
		if label == "" {
			continue
		}
		switch res.Properties["Kind"] {
		case nil, "", "UNIT":
			links.LinkResolver(api, id, dataSource(api, res.Properties), "Properties.DataSourceName", label)
		case "PIPELINE":
			pipeline, _ := res.Properties["PipelineConfig"].(map[string]any)
			functions, _ := pipeline["Functions"].([]any)
			for _, ref := range functions {
				fn := doc.resolve(ref, appsyncFunction, "FunctionId")
				if owners[fn] == api {
					links.LinkResolver(api, id, dataSource(api, doc.Resources[fn].Properties), "Properties.PipelineConfig.Functions", label)
				}
			}
		}
	}
	links.LinkSources(owners)
}

func (doc template) appSyncTarget(props map[string]any) (target, property string) {
	switch props["Type"] {
	case "AWS_LAMBDA":
		cfg, _ := props["LambdaConfig"].(map[string]any)
		return doc.resolve(cfg["LambdaFunctionArn"], lambdaFunction, "Arn"), "Properties.LambdaConfig.LambdaFunctionArn"
	case "AMAZON_DYNAMODB":
		cfg, _ := props["DynamoDBConfig"].(map[string]any)
		return doc.resolve(cfg["TableName"], dynamoTable, ""), "Properties.DynamoDBConfig.TableName"
	}
	return "", ""
}
