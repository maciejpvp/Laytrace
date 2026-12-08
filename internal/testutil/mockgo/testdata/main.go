package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	mode := os.Getenv("MOCK_GO_MODE")
	if mode == "fail" {
		fmt.Fprintln(os.Stderr, "CANARY_SECRET")
		os.Exit(1)
	}
	if os.Getenv("AWS_ACCESS_KEY_ID") != "" || os.Getenv("PULUMI_ACCESS_TOKEN") != "" ||
		os.Getenv("GOPROXY") != "off" || os.Getenv("GOWORK") != "off" {
		os.Exit(1)
	}
	if _, err := os.Stat("zz_laytrace_simulation_test.go"); err != nil {
		os.Exit(1)
	}
	if mode == "nested" {
		for _, path := range []string{filepath.Join(".aws", "credentials"), ".env"} {
			if _, err := os.Stat(filepath.Join("..", "..", path)); !os.IsNotExist(err) {
				os.Exit(1)
			}
		}
	}
	const capture = `{"version":3,"deployment":{"resources":[{"urn":"urn:pulumi:dev::base::pulumi:pulumi:Stack::base-dev","type":"pulumi:pulumi:Stack"},{"urn":"urn:pulumi:dev::base::test:Resource::item","type":"test:Resource"}]}}`
	if err := os.WriteFile(os.Getenv("LAYTRACE_CAPTURE"), []byte(capture), 0600); err != nil {
		os.Exit(1)
	}
}
