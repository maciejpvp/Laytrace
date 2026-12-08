//go:build unix

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestCDKPreviewSIGTERMWaitsForCleanup(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "node_modules", ".bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cdk.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	cdkFixture, err := os.ReadFile("../../testdata/cdk/change-set-preflight.sh")
	if err != nil {
		t.Fatal(err)
	}
	awsFixture, err := os.ReadFile("../../testdata/cdk/describe-stacks.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "aws"), awsFixture, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cdk := `#!/bin/sh
set -eu
` + string(cdkFixture) + `test "$4" = --method=change-set
touch started
while [ ! -f release ]; do sleep 0.01; done
mv started cleaned
`
	if err := os.WriteFile(filepath.Join(bin, "cdk"), []byte(cdk), 0700); err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(dir, "release")
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0600) })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLaytraceProcess$", "--",
		"preview", "--provider=aws-cdk", "--cdk-diff-method=change-set", "--no-open")
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "LAYTRACE_TEST_PROCESS=1")
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("Laytrace exited before CDK ran: %v\n%s", err, output.String())
		case <-ctx.Done():
			t.Fatal("CDK did not start")
		case <-tick.C:
		}
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		t.Fatalf("Laytrace exited before CDK could clean up: %v\n%s", err, output.String())
	case <-time.After(100 * time.Millisecond):
	}
	if err := os.WriteFile(release, nil, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(output.String(), "CDK diff was canceled") ||
			strings.Contains(output.String(), "cleanup could not be confirmed") {
			t.Fatalf("expected cancellation after cleanup: %v\n%s", err, output.String())
		}
	case <-ctx.Done():
		t.Fatal("Laytrace did not exit after CDK cleanup")
	}
	if _, err := os.Stat(filepath.Join(dir, "cleaned")); err != nil {
		t.Fatalf("CDK did not finish cleanup: %v", err)
	}
}
