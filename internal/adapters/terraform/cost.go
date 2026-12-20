package terraform

import (
	"encoding/json"
	"strings"

	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

func (doc plan) collectCosts(inventory *cost.Inventory, before, after map[string]resource, beforeIDs map[string]string, nodes map[string]graph.Node, changes map[string]graph.Change) {
	priorChanges := make(map[string]resourceChange)
	plannedChanges := make(map[string]resourceChange)
	for _, entry := range doc.Changes {
		if entry.Deposed != "" {
			continue
		}
		address := entry.Address
		plannedChanges[address] = entry
		if changes[address] == graph.Create {
			continue
		}
		if previous := entry.PreviousAddress; previous != "" && (beforeIDs[previous] == nodes[address].ID || beforeIDs[address] == "") {
			address = previous
		}
		priorChanges[address] = entry
	}

	inventory.Compare = true
	missingPrior := false
	for address, res := range before {
		entry := priorChanges[address]
		item, ok := res.costResource(entry.Change.Before, entry.Change.BeforeSensitive)
		if !ok {
			continue
		}
		item.ID = beforeIDs[address]
		inventory.Before = append(inventory.Before, item)
		missingPrior = missingPrior || (res.Values == nil && entry.Change.Before == nil)
	}
	for address, entry := range priorChanges {
		if _, exists := before[address]; exists {
			continue
		}
		item, ok := entry.resource.costResource(entry.Change.Before, entry.Change.BeforeSensitive)
		if !ok {
			continue
		}
		if entry.Change.Before == nil {
			missingPrior = true
			continue
		}
		item.ID = nodes[entry.Address].ID
		inventory.Before = append(inventory.Before, item)
	}
	if missingPrior {
		inventory.BeforeIssues = append(inventory.BeforeIssues, "Some Terraform resources are missing prior-state values.")
	}
	for address, res := range after {
		entry := plannedChanges[address]
		if item, ok := res.costResource(entry.Change.After, entry.Change.AfterSensitive, entry.Change.AfterUnknown); ok {
			inventory.After = append(inventory.After, item)
		}
	}
	linkLambdaCosts(inventory.Before)
	linkLambdaCosts(inventory.After)
}

func (res resource) costResource(fallback map[string]json.RawMessage, masks ...json.RawMessage) (cost.Resource, bool) {
	if res.Mode != "managed" || !strings.HasPrefix(res.Type, "aws_") ||
		(res.Provider != "" && res.Provider != "aws" && res.Provider != "hashicorp/aws" && !strings.HasSuffix(res.Provider, "/hashicorp/aws")) {
		return cost.Resource{}, false
	}
	model := terraformCostModels[res.Type]
	fields := make(map[string]any)
	var maskValues []any
	for _, raw := range masks {
		var mask any
		if json.Unmarshal(raw, &mask) == nil {
			maskValues = append(maskValues, mask)
		}
	}
	for _, spec := range strings.Fields(model.fields + " region arn") {
		field, alias, _ := strings.Cut(spec, ":")
		if value, ok := res.maskedValue(field, fallback, maskValues); ok {
			fields[field] = value
			if alias != "" {
				fields[alias] = value
			}
		}
	}
	normalizeTerraformCostFields(res.Type, fields)
	region, _ := fields["region"].(string)
	if !cost.ValidRegion(region) {
		arn, _ := fields["arn"].(string)
		if parts := strings.SplitN(arn, ":", 6); len(parts) == 6 && parts[0] == "arn" {
			region = parts[3]
		}
	}

	node := res.node(res.Address, graph.Unchanged)
	service := node.Service
	switch res.Type {
	case "aws_instance", "aws_nat_gateway", "aws_ebs_volume", "aws_volume_attachment", "aws_eip", "aws_eip_association",
		"aws_vpc", "aws_subnet", "aws_security_group", "aws_security_group_rule", "aws_vpc_security_group_ingress_rule", "aws_vpc_security_group_egress_rule",
		"aws_internet_gateway", "aws_route", "aws_route_table", "aws_route_table_association", "aws_network_acl", "aws_network_acl_rule", "aws_network_acl_association":
		service = "ec2"
	case "aws_scheduler_schedule":
		service = "eventbridge"
	case "aws_cloudwatch_log_group":
		service = "logs"
	}
	return cost.Resource{
		ID: node.ID, Name: node.Name, Stack: node.Stack, Type: res.Type, ModelType: model.kind,
		Service: service, Region: region, Properties: fields,
	}, true
}

func (res resource) maskedValue(field string, fallback map[string]json.RawMessage, masks []any) (any, bool) {
	raw, present := res.Values[field]
	if !present {
		raw = fallback[field]
	}
	var value any
	_ = json.Unmarshal(raw, &value)
	present = value != nil
	var sensitive any
	_ = json.Unmarshal(res.Sensitive[field], &sensitive)
	if sensitive != nil && sensitive != false {
		value = maskTerraformCostValue(value, sensitive)
		present = true
	}
	for _, mask := range masks {
		if fields, ok := mask.(map[string]any); ok {
			mask = fields[field]
		}
		if mask != nil && mask != false {
			value = maskTerraformCostValue(value, mask)
			present = true
		}
	}
	return unresolvedCostFields(value), present
}

type maskedCostValue struct{}

func maskTerraformCostValue(value, mask any) any {
	if _, masked := value.(maskedCostValue); masked {
		return value
	}
	switch mask := mask.(type) {
	case nil:
		return value
	case bool:
		if !mask {
			return value
		}
	case []any:
		items, _ := value.([]any)
		if len(items) < len(mask) {
			items = append(items, make([]any, len(mask)-len(items))...)
		}
		for i, child := range mask {
			items[i] = maskTerraformCostValue(items[i], child)
		}
		return items
	case map[string]any:
		fields, _ := value.(map[string]any)
		if fields == nil {
			fields = make(map[string]any)
		}
		for key, child := range mask {
			fields[key] = maskTerraformCostValue(fields[key], child)
		}
		return fields
	}
	return maskedCostValue{}
}

func unresolvedCostFields(value any) any {
	switch value := value.(type) {
	case maskedCostValue:
		return nil
	case []any:
		for i, child := range value {
			value[i] = unresolvedCostFields(child)
		}
	case map[string]any:
		for key, child := range value {
			value[key] = unresolvedCostFields(child)
		}
	}
	return value
}

func linkLambdaCosts(resources []cost.Resource) {
	functions := make(map[string]int)
	for i, item := range resources {
		if item.Type != lambdaType {
			continue
		}
		arn, _ := item.Properties["arn"].(string)
		name, _ := item.Properties["function_name"].(string)
		for _, key := range []string{arn, regionalLambdaName(item.Region, name)} {
			if key == "" {
				continue
			}
			if _, duplicate := functions[key]; duplicate {
				functions[key] = 0
			} else {
				functions[key] = i + 1
			}
		}
	}
	for i := range resources {
		item := &resources[i]
		if item.Type != "aws_lambda_provisioned_concurrency_config" {
			continue
		}
		name, _ := item.Properties["function_name"].(string)
		index := functions[name]
		if index == 0 {
			index = functions[regionalLambdaName(item.Region, name)]
		}
		if index > 0 {
			item.LinkLambda(resources[index-1])
		}
	}
}

func regionalLambdaName(region, name string) string {
	if cost.ValidRegion(region) && name != "" {
		return region + ":" + name
	}
	return ""
}
