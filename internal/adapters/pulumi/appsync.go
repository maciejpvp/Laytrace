package pulumi

import (
	"encoding/json"
	"strings"

	"laytrace/internal/adapter"
	"laytrace/internal/graph"
)

const (
	appsyncAPIType      = "aws:appsync/graphQLApi:GraphQLApi"
	appsyncSourceType   = "aws:appsync/dataSource:DataSource"
	appsyncFunctionType = "aws:appsync/function:Function"
	appsyncResolverType = "aws:appsync/resolver:Resolver"
)

func (a *awsResolver) linkAppSync(resources []resource) {
	owners := map[string]string{}
	sources, functions := adapter.AppSyncNames{}, adapter.AppSyncNames{}
	links := adapter.NewAppSyncLinks(func(from, to string, evidence graph.Evidence) {
		a.flow(from, to, graph.ConnectsTo, evidence)
	})
	index := func(entries adapter.AppSyncNames, api, value, urn string) {
		if value == "" || value == "[secret]" || strings.Contains(value, unknownValue) {
			return
		}
		entries.Add(api, value, urn)
	}
	for _, r := range resources {
		switch r.Type {
		case appsyncSourceType, appsyncFunctionType, appsyncResolverType, "aws:appsync/apiKey:ApiKey":
		default:
			continue
		}
		api := a.resolve(r, "apiId", appsyncAPIType)
		if api == "" {
			continue
		}
		owners[r.URN] = api
		property := "inputs.apiId"
		if unavailable(r.Inputs["apiId"]) {
			property = "propertyDependencies.apiId"
		}
		a.relate(r.URN, api, graph.DependsOn, graph.Evidence{
			Source: graph.AppSyncAPISource, Resource: r.URN, Property: property,
		})
		switch r.Type {
		case appsyncSourceType:
			index(sources, api, scalar(r.Inputs["name"]), r.URN)
			index(sources, api, scalar(r.Outputs["name"]), r.URN)
			target, property := a.appSyncTarget(r)
			links.AddSource(r.URN, target, property)
		case appsyncFunctionType:
			index(functions, api, scalar(r.Outputs["functionId"]), r.URN)
			if apiID := a.byURN[api].ID; apiID != "" {
				if functionID, ok := strings.CutPrefix(r.ID, apiID+"-"); ok {
					index(functions, api, functionID, r.URN)
				}
			}
		}
	}
	dataSource := func(api string, r resource) string {
		raw := r.Inputs["dataSource"]
		if unavailable(raw) {
			if urn := a.dependency(r, "dataSource", appsyncSourceType); owners[urn] == api {
				return urn
			}
			return ""
		}
		return sources[[2]string{api, scalar(raw)}]
	}

	for urn, api := range owners {
		r := a.byURN[urn]
		if r.Type != appsyncResolverType {
			continue
		}
		label := graph.AppSyncField(scalar(r.Inputs["type"]), scalar(r.Inputs["field"]))
		if label == "" {
			continue
		}
		switch scalar(r.Inputs["kind"]) {
		case "", "UNIT":
			property := "inputs.dataSource"
			if unavailable(r.Inputs["dataSource"]) {
				property = "propertyDependencies.dataSource"
			}
			links.LinkResolver(api, urn, dataSource(api, r), property, label)
		case "PIPELINE":
			var pipeline struct{ Functions []json.RawMessage }
			raw := r.Inputs["pipelineConfig"]
			if json.Unmarshal(raw, &pipeline) == nil {
				for _, value := range pipeline.Functions {
					fn := functions[[2]string{api, scalar(value)}]
					links.LinkResolver(api, urn, dataSource(api, a.byURN[fn]), "inputs.pipelineConfig.functions", label)
				}
			}
			// Whole-property dependencies cannot identify an individual step in a partially known list.
			if unavailable(raw) && (len(pipeline.Functions) == 0 ||
				(len(pipeline.Functions) == 1 && unavailable(pipeline.Functions[0]))) {
				if fn := a.dependency(r, "pipelineConfig", appsyncFunctionType); owners[fn] == api {
					links.LinkResolver(api, urn, dataSource(api, a.byURN[fn]), "propertyDependencies.pipelineConfig", label)
				}
			}
		}
	}
	links.LinkSources(owners)
}

func (a *awsResolver) appSyncTarget(r resource) (target, property string) {
	var config, field, kind string
	switch scalar(r.Inputs["type"]) {
	case "AWS_LAMBDA":
		config, field, kind = "lambdaConfig", "functionArn", lambdaType
	case "AMAZON_DYNAMODB":
		config, field, kind = "dynamodbConfig", "tableName", tableType
	default:
		return "", ""
	}
	raw := r.Inputs[config]
	var values map[string]json.RawMessage
	_ = json.Unmarshal(raw, &values)
	value := values[field]
	if unavailable(value) && (unavailable(raw) || len(value) != 0) {
		return a.dependency(r, config, kind), "propertyDependencies." + config
	}
	return a.find(scalar(value), kind), "inputs." + config + "." + field
}
