package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"laytrace/internal/adapter"
	"laytrace/internal/adapters/terraform"
	"laytrace/internal/app"
	"laytrace/internal/cost"
)

const terraformCostPlan = `{
  "format_version":"1.2",
  "configuration":{"root_module":{}},
  "planned_values":{"root_module":{"resources":[
    {"address":"aws_lambda_function.worker","name":"worker","type":"aws_lambda_function","mode":"managed",
     "values":{"memory_size":512,"arn":"arn:aws:lambda:us-east-1:123456789012:function:worker","environment":{"token":"CANARY_TERRAFORM_SECRET"}}},
    {"address":"aws_nat_gateway.gateway","name":"gateway","type":"aws_nat_gateway","mode":"managed"}
  ]}},
  "resource_changes":[
    {"address":"aws_lambda_function.worker","name":"worker","type":"aws_lambda_function","mode":"managed",
     "change":{"actions":["update"],"before":{"memory_size":128,"region":"us-east-1"}}},
    {"address":"aws_nat_gateway.gateway","name":"gateway","type":"aws_nat_gateway","mode":"managed",
     "change":{"actions":["create"],"before":null,"before_sensitive":false,"after":{}}}
  ]
}`

func TestTerraformRenderCosts(t *testing.T) {
	plan := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(plan, []byte(terraformCostPlan), 0600); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	cli := newTestCLI(&logs, &logs, map[string]app.Provider{"terraform": {Adapter: adapter.New(terraform.Adapter{})}})
	checkTerraformCostReport(t, cli, &logs, "render", "--input", plan)
}

func checkTerraformCostReport(t *testing.T, cli *CLI, logs *bytes.Buffer, command string, flags ...string) {
	t.Helper()
	transport := http.DefaultTransport
	http.DefaultTransport = terraformPricingFixture{}
	t.Cleanup(func() { http.DefaultTransport = transport })
	dir := t.TempDir()
	html, graph, costs := filepath.Join(dir, "report.html"), filepath.Join(dir, "graph.json"), filepath.Join(dir, "costs.json")
	assumptions, rules := filepath.Join(dir, "assumptions.json"), filepath.Join(dir, "rules.json")
	for file, contents := range map[string]string{
		assumptions: `{"version":2,"activeUsers":10,"workflows":[{"id":"run","label":"Run","after":{"runsPerUser":1,"steps":[
		  {"id":"worker","label":"Worker","resource":{"name":"worker","type":"aws_lambda_function","stack":"Terraform root"},
		   "meters":[{"label":"Duration","usage":"lambdaMs","quantity":100}]}
		]}}]}`,
		rules: `{"aws_nat_gateway":{"perMillion":[{"serviceCode":"AmazonEC2","usageType":"NatGateway-Hours","unit":"Hrs","operation":"NatGateway","quantity":100}]}}`,
	} {
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{command, "--provider=terraform", "--costs", "--cost-region=eu-west-1", "--output", html,
		"--graph-output", graph, "--cost-output", costs, "--cost-assumptions", assumptions, "--cost-rules", rules}
	if cli.Run(append(args, flags...)) != 0 {
		t.Fatal(logs.String())
	}
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("CANARY_TERRAFORM_SECRET")) {
			t.Fatal("Terraform report exposed plaintext")
		}
		return data
	}
	var report cost.Report
	if err := json.Unmarshal(read(costs), &report); err != nil {
		t.Fatal(err)
	}
	if report.Before == nil || len(*report.Before) != 1 || len(report.After) != 2 || report.Fallback != "eu-west-1" {
		t.Fatalf("unexpected report snapshots: %+v", report)
	}
	const duration = "AWSLambda/us-east-1/duration/Lambda-GB-Second"
	const gateway = "AmazonEC2/eu-west-1/gateway/Hrs"
	charge := func(item cost.Metric, rate string, quantity float64) {
		t.Helper()
		for _, line := range item.Charges {
			if line.Rate == rate && line.Quantity == quantity {
				return
			}
		}
		t.Fatalf("expected %g at %s, got %+v", quantity, rate, item)
	}
	oldWorker := (*report.Before)[0]
	charge(oldWorker.Usage, duration, 125)
	for _, item := range report.After {
		switch item.Service {
		case "lambda":
			if item.ID != oldWorker.ID {
				t.Fatal("Lambda graph ID changed between snapshots")
			}
			charge(item.Usage, duration, 500)
		case "ec2":
			charge(item.Monthly, gateway, 730)
			charge(item.Usage, gateway, 100)
		default:
			t.Fatalf("unexpected service: %s", item.Service)
		}
	}
	meter := report.Workflows.Items[0].After.Steps[0].Meters[0]
	charge(meter.Pricing, duration, 0.0005)
	if !bytes.Contains(read(html), []byte(gateway)) || !bytes.Contains(read(graph), []byte(oldWorker.ID)) {
		t.Fatal("HTML or graph sidecar did not include Terraform report data")
	}
}

type terraformPricingFixture struct{}

func (terraformPricingFixture) RoundTrip(req *http.Request) (*http.Response, error) {
	const header = "SKU,TermType,Currency,Region Code,usageType,Unit,operation,StartingRange,EndingRange,PricePerUnit\n"
	status, body := http.StatusOK, ""
	switch req.URL.Path {
	case "/offers/v1.0/aws/index.json":
		body = `{"offers":{"AWSLambda":{},"AmazonEC2":{}}}`
	case "/offers/v1.0/aws/AWSLambda/current/us-east-1/index.csv":
		body = header + "request,OnDemand,USD,us-east-1,Request,Requests,,0,Inf,0.0000002\n" +
			"duration,OnDemand,USD,us-east-1,Lambda-GB-Second,Lambda-GB-Second,,0,Inf,0.000016\n"
	case "/offers/v1.0/aws/AmazonEC2/current/eu-west-1/index.csv":
		body = header + "gateway,OnDemand,USD,eu-west-1,NatGateway-Hours,Hrs,NatGateway,0,Inf,0.05\n"
	default:
		status = http.StatusNotFound
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
}
