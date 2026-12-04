package main

import (
	"fmt"
	"os"

	"laytrace/internal/adapter"
	"laytrace/internal/adapters/awscdk"
	"laytrace/internal/adapters/pulumi"
	"laytrace/internal/adapters/pulumi/simulate"
	"laytrace/internal/adapters/terraform"
	"laytrace/internal/app"
	"laytrace/internal/cli"
)

var (
	version = "dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Printf("laytrace %s (commit %s, built %s)\n", version, commit, date)
		return
	}

	application := app.New(map[string]app.Provider{
		"aws-cdk":   {Adapter: adapter.New(awscdk.Adapter{})},
		"pulumi":    {Adapter: adapter.New(pulumi.Adapter{}), MockTopology: simulate.RunInputs},
		"terraform": {Adapter: adapter.New(terraform.Adapter{})},
	}, func(message string) {
		fmt.Fprintln(os.Stderr, message)
	})
	os.Exit(cli.New(os.Stdout, os.Stderr, application).Run(os.Args[1:]))
}
