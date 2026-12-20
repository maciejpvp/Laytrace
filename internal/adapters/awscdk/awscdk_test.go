package awscdk

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"laytrace/internal/graph"
)

func TestReadInputs(t *testing.T) {
	const fixture = "../../../testdata/awscdk/Example.template.json"
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	open := func(path string) (io.Reader, error) {
		if path == "Other.template.json" {
			return strings.NewReader(`{"Resources":{"Worker":{"Type":"AWS::Lambda::Function","DependsOn":"Queue"}}}`), nil
		}
		if path != fixture {
			t.Fatalf("unexpected input path %q", path)
		}
		return bytes.NewReader(data), nil
	}
	g, err := (Adapter{}).ReadInputs([]string{fixture, "Second=Other.template.json"}, open, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Nodes) != 12 || g.OmittedRelations != 2 {
		t.Fatalf("got %d nodes and %d omitted dependencies", len(g.Nodes), g.OmittedRelations)
	}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	nodes := map[string]graph.Node{}
	for _, node := range g.Nodes {
		nodes[node.Stack+"/"+node.Name] = node
	}
	worker, other := nodes["Example/Worker"], nodes["Second/Worker"]
	if worker.ID == "" || other.ID == "" || worker.ID == other.ID || worker.Change != "" ||
		worker.Type != lambdaFunction || worker.Service != "lambda" || worker.Provider != "aws" {
		t.Fatalf("unexpected workers: %+v and %+v", worker, other)
	}
	type relation struct {
		from, to string
		kind     graph.Kind
	}
	want := map[relation][]string{
		{"Worker", "Queue", graph.DependsOn}:  {"DependsOn", "Fn::Sub", "Ref"},
		{"Worker", "Bucket", graph.DependsOn}: {"Fn::GetAtt"},
		{"Worker", "Table", graph.ConnectsTo}: {"Lambda environment", "Lambda environment"},
		{"Queue", "Worker", graph.Triggers}:   {"EventSourceMapping"},
		{"Table", "Worker", graph.Triggers}:   {"EventSourceMapping"},
		{"Bucket", "Worker", graph.Triggers}:  {"S3 notification", "S3 notification"},
		{"Api", "Worker", graph.ConnectsTo}:   {"AppSync data source"},
		{"Api", "Table", graph.ConnectsTo}:    {"AppSync data source"},
	}
	for rel, sources := range want {
		from, to := nodes["Example/"+rel.from].ID, nodes["Example/"+rel.to].ID
		var got []string
		for _, edge := range g.Edges {
			if edge.From == from && edge.To == to && edge.Kind == rel.kind {
				for _, evidence := range edge.Evidence {
					got = append(got, evidence.Source)
				}
			}
		}
		if !reflect.DeepEqual(got, sources) {
			t.Errorf("%+v evidence = %v, want %v", rel, got, sources)
		}
	}
	for _, edge := range g.Edges {
		if edge.From == other.ID || edge.To == other.ID {
			t.Errorf("linked across stack boundaries: %+v", edge)
		}
	}
	reordered, err := (Adapter{}).ReadInputs([]string{"Second=Other.template.json", fixture}, open, nil)
	if err != nil || !reflect.DeepEqual(g, reordered) {
		t.Fatalf("changing input order changed the normalized graph: %v", err)
	}
	encoded, err := json.Marshal(g)
	if err != nil || bytes.Contains(encoded, []byte("CANARY_CDK_SECRET")) {
		t.Fatalf("invalid or unsafe graph JSON: %v", err)
	}
	if _, err := (Adapter{}).ReadInputs([]string{fixture, fixture}, open, nil); err == nil {
		t.Fatal("accepted repeated stack name")
	}
}

func TestReadInputsRejectsInvalidTemplates(t *testing.T) {
	for _, input := range []string{
		`{"Resources":{"Example":`,
		`{"artifacts":{}}`,
		`{"Resources":{}} {"Resources":{}}`,
		`{"Resources":{"Example":{"Type":"AWS::SQS::Queue","DependsOn":true}}}`,
		`{"Resources":{"Example":{"Type":""}}}`,
	} {
		_, err := (Adapter{}).ReadInputs([]string{"example.json"}, func(string) (io.Reader, error) {
			return strings.NewReader(input), nil
		}, nil)
		if err == nil {
			t.Errorf("accepted invalid template %q", input)
		}
	}
}

func TestIoTDeliveryFlow(t *testing.T) {
	const input = `{"Resources":{
	  "Bucket":{"Type":"AWS::S3::Bucket"},
	  "Stream":{"Type":"AWS::KinesisFirehose::DeliveryStream","Properties":{"ExtendedS3DestinationConfiguration":{"BucketARN":{"Fn::GetAtt":["Bucket","Arn"]}}}},
	  "Rule":{"Type":"AWS::IoT::TopicRule","Properties":{"TopicRulePayload":{"RuleDisabled":false,"Actions":[{"Firehose":{"DeliveryStreamName":{"Ref":"Stream"}}}]}}}
	}}`
	for _, disabled := range []bool{false, true} {
		g, err := (Adapter{}).ReadInputs([]string{"example.json"}, func(string) (io.Reader, error) {
			body := input
			if disabled {
				body = strings.Replace(input, "false", "true", 1)
			}
			return strings.NewReader(body), nil
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]string{}
		for _, node := range g.Nodes {
			names[node.ID] = node.Name
		}
		want := map[string]graph.Kind{"Stream → Bucket": graph.ConnectsTo}
		if !disabled {
			want["Rule → Stream"] = graph.Triggers
		}
		got := map[string]graph.Kind{}
		dependencies := 0
		for _, edge := range g.Edges {
			if edge.Kind == graph.DependsOn {
				dependencies++
				continue
			}
			got[names[edge.From]+" → "+names[edge.To]] = edge.Kind
		}
		if !reflect.DeepEqual(got, want) || dependencies != 2 {
			t.Fatalf("flows %v, dependencies %d", got, dependencies)
		}
	}
}

func TestStateMachineConfiguration(t *testing.T) {
	const input = `{"Resources":{
	  "Bucket":{"Type":"AWS::S3::Bucket"},
	  "Worker":{"Type":"AWS::Lambda::Function","Properties":{"Environment":{"Variables":{"BUCKET":{"Ref":"Bucket"}}}}},
	  "Queue":{"Type":"AWS::Batch::JobQueue"},
	  "Other":{"Type":"AWS::Lambda::Function"},
	  "Workflow":{"Type":"AWS::StepFunctions::StateMachine","DependsOn":"Other","Properties":{
	    "DefinitionString":{"Fn::Join":["",["prefix",{"Fn::GetAtt":["Worker","Arn"]}]]},
	    "DefinitionSubstitutions":{"queue":{"Ref":"Queue"}}}}
	}}`
	g, err := (Adapter{}).ReadInputs([]string{"example.json"}, func(string) (io.Reader, error) { return strings.NewReader(input), nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	properties := map[string]bool{}
	for _, e := range g.Edges {
		if e.Kind == graph.ConnectsTo {
			properties[e.Evidence[0].Property] = true
		}
	}
	if len(g.Edges) != 7 || !properties["Properties.DefinitionString"] || !properties["Properties.DefinitionSubstitutions"] || !properties["Properties.Environment.Variables.BUCKET"] {
		t.Fatalf("unexpected connections %v", properties)
	}
}
