package terraform

import (
	"io"
	"os"
	"strings"
	"testing"

	"laytrace/internal/cost"
	"laytrace/internal/graph"
)

func TestTerraformCostSnapshotsUseGraphIDs(t *testing.T) {
	file, err := os.Open("../../../testdata/terraform/shop.plan.json")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	var inventory cost.Inventory
	g, err := (Adapter{}).ReadInputs([]string{"plan"}, func(string) (io.Reader, error) { return file, nil }, &inventory)
	if err != nil {
		t.Fatal(err)
	}
	if !inventory.Compare || len(inventory.Before) != 3 || len(inventory.After) != 7 {
		t.Fatalf("unexpected inventory sizes: before %d, after %d", len(inventory.Before), len(inventory.After))
	}
	nodes := map[string]graph.Node{}
	for _, node := range g.Nodes {
		nodes[node.ID] = node
	}
	before := map[string]cost.Resource{}
	for _, item := range inventory.Before {
		node := nodes[item.ID]
		if node.Type != item.Type || node.Change == graph.Create {
			t.Fatalf("unexpected prior resource: %+v", item)
		}
		before[item.ID] = item
	}
	for _, item := range inventory.After {
		node := nodes[item.ID]
		if node.Type != item.Type || node.Change == graph.Delete {
			t.Fatalf("unexpected planned resource: %+v", item)
		}
		if item.Name == "orders" && before[item.ID].Name != "previous" {
			t.Fatalf("Terraform move did not retain the same graph ID: %+v", item)
		}
	}
}

func TestTerraformCostValueSources(t *testing.T) {
	const input = `{
	  "format_version": "1.2",
	  "configuration": {"root_module": {}},
	  "planned_values": {"root_module": {"resources": [
	    {"address":"aws_lambda_function.worker","name":"worker","type":"aws_lambda_function","mode":"managed",
	     "values":{"region":"eu-central-1","memory_size":512,"ephemeral_storage":[{"size":1024}]}},
	    {"address":"aws_dynamodb_table.created","name":"created","type":"aws_dynamodb_table","mode":"managed"},
	    {"address":"aws_sqs_queue.update","name":"update","type":"aws_sqs_queue","mode":"managed"},
	    {"address":"aws_lambda_function.foreign","name":"foreign","type":"aws_lambda_function","mode":"managed","provider_name":"registry.example.com/not-aws/aws"}
	  ]}},
	  "resource_changes": [
	    {"address":"aws_lambda_function.worker","name":"worker","type":"aws_lambda_function","mode":"managed",
	     "change":{"actions":["update"],"before":{"memory_size":128,"arn":"arn:aws:lambda:us-east-1:123456789012:function:worker"},
	               "after":{"memory_size":256,"architectures":["arm64"],"package_type":"Zip","environment":{"token":"CANARY"}},
	               "after_unknown":{"ephemeral_storage":[{"size":true}]},"after_sensitive":{"region":true,"memory_size":true}}},
	    {"address":"aws_dynamodb_table.created","name":"created","type":"aws_dynamodb_table","mode":"managed",
	     "change":{"actions":["create"],"after":{"billing_mode":"PROVISIONED","global_secondary_index":[{"read_capacity":3,"write_capacity":2}]},
	               "after_unknown":{"global_secondary_index":[{"write_capacity":true}]}}},
	    {"address":"aws_sqs_queue.update","name":"update","type":"aws_sqs_queue","mode":"managed","change":{"actions":["update"]}},
	    {"address":"aws_s3_bucket.removed","name":"removed","type":"aws_s3_bucket","mode":"managed",
	     "change":{"actions":["delete"],"before":{"region":"us-west-2"}}}
	  ]
	}`
	var inventory cost.Inventory
	g, err := (Adapter{}).readPlan(strings.NewReader(input), nil, previewSources{}, &inventory)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Before) != 2 || len(inventory.After) != 3 || len(inventory.BeforeIssues) != 1 {
		t.Fatalf("unexpected inventory: %+v", inventory)
	}
	byName := func(resources []cost.Resource, name string) cost.Resource {
		t.Helper()
		for _, resource := range resources {
			if resource.Name == name {
				return resource
			}
		}
		t.Fatalf("missing %s", name)
		return cost.Resource{}
	}
	oldWorker := byName(inventory.Before, "worker")
	if oldWorker.Region != "us-east-1" || oldWorker.Properties["memorySize"] != 128.0 {
		t.Fatalf("wrong prior values: %+v", oldWorker)
	}
	worker := byName(inventory.After, "worker")
	memory, masked := worker.Properties["memorySize"]
	storage := worker.Properties["ephemeralStorage"].(map[string]any)
	if worker.ID != oldWorker.ID || !containsResourceID(g, worker.ID) ||
		!masked || memory != nil || storage["size"] != nil || worker.Region != "" ||
		worker.Properties["packageType"] != "Zip" || worker.Properties["environment"] != nil {
		t.Fatalf("unexpected planned values: %+v", worker)
	}
	table := byName(inventory.After, "created")
	index := table.Properties["globalSecondaryIndexes"].([]any)[0].(map[string]any)
	if index["readCapacity"] != 3.0 || index["writeCapacity"] != nil {
		t.Fatalf("wrong index values: %+v", index)
	}
	if item := byName(inventory.Before, "removed"); item.Region != "us-west-2" || !containsResourceID(g, item.ID) {
		t.Fatalf("removed resource was not restored from the change: %+v", item)
	}
}

func containsResourceID(g graph.Graph, id string) bool {
	for _, node := range g.Nodes {
		if node.ID == id {
			return true
		}
	}
	return false
}
