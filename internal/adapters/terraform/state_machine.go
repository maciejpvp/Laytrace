package terraform

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"laytrace/internal/graph"
)

var taskName = regexp.MustCompile(`^[\pL\pN_][\pL\pN_. -]{0,127}$`)
var lambdaTaskARN = regexp.MustCompile(`^arn:[a-z0-9-]+:states:::lambda:invoke(\.waitForTaskToken)?$`)

type stateMachine struct {
	States map[string]struct {
		Type       string
		Resource   string
		Parameters json.RawMessage
		Arguments  json.RawMessage
		Iterator   *stateMachine
		Processor  *stateMachine `json:"ItemProcessor"`
		Branches   []stateMachine
	}
}

func (a awsFlows) linkStateMachine(id string, res flowResource) {
	linkTask := func(path, target, details string) {
		label := "Lambda task"
		if taskName.MatchString(path) {
			label = "Task " + path
		}
		a.edge(id, id, target, graph.ConnectsTo, "definition.States", label, details)
	}
	for _, to := range a.references(res, "definition", nil, "aws_batch_job_definition", "aws_batch_job_queue") {
		a.edge(id, id, to, graph.ConnectsTo, "definition", "Batch configuration", "")
	}
	var definition stateMachine
	if body := res.value("definition"); body != "" && json.Unmarshal([]byte(body), &definition) == nil {
		definition.lambdaTasks("", func(path, target string) {
			linkTask(path, a.lambdaByValue(target), "")
		})
		return
	}
	targets := a.references(res, "definition", nil, lambdaType)
	labeled := map[string]bool{}
	if !res.sensitive("definition") {
		for _, task := range a.sources.tasks[res.scope.qualify(res.config.Address)] {
			to := single(a.expressionTargets(res.scope, referenceGroups{{task.reference}}, nil, lambdaType))
			if slices.Contains(targets, to) {
				linkTask(task.path, to, "Declared in Terraform · Definition unavailable in plan")
				labeled[to] = true
			}
		}
	}
	for _, to := range targets {
		if !labeled[to] {
			a.edge(id, id, to, graph.ConnectsTo, "definition", "State machine definition", "")
		}
	}
}

func (m stateMachine) lambdaTasks(prefix string, link func(path, target string)) {
	for name, state := range m.States {
		path := prefix + name
		if state.Type == "Task" {
			switch {
			case lambdaARN.MatchString(state.Resource), strings.HasPrefix(state.Resource, "${"):
				link(path, state.Resource)
			case lambdaTaskARN.MatchString(state.Resource):
				for _, input := range []json.RawMessage{state.Parameters, state.Arguments} {
					var call struct{ FunctionName string }
					if json.Unmarshal(input, &call) == nil && call.FunctionName != "" {
						link(path, call.FunctionName)
						break
					}
				}
			}
		}
		for _, branch := range state.Branches {
			branch.lambdaTasks(path+".", link)
		}
		for _, nested := range []*stateMachine{state.Iterator, state.Processor} {
			if nested != nil {
				nested.lambdaTasks(path+".", link)
			}
		}
	}
}
