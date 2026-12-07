//go:build unix

package awscdk

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChangeSetCleanupDeadlineStopsChild(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := reader.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = writer.Close()
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", `
		(while [ ! -f release ]; do sleep 0.01; done) &
		printf 'ready\n' >&3
		wait
	`)
	cmd.Dir = t.TempDir()
	cmd.ExtraFiles = []*os.File{writer}
	cmd.WaitDelay = time.Second
	t.Cleanup(func() { _ = os.WriteFile(filepath.Join(cmd.Dir, "release"), nil, 0600) })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := runChangeSetCommand(ctx, cmd, 50*time.Millisecond)
		_ = writer.Close()
		done <- err
	}()
	status := bufio.NewReader(reader)
	if line, err := status.ReadString('\n'); err != nil || line != "ready\n" {
		t.Fatalf("CDK subprocess did not start: %q, %v", line, err)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation at cleanup deadline, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("CDK command did not stop at cleanup deadline")
	}
	if _, err := status.ReadByte(); err != io.EOF {
		t.Fatalf("CDK's child still holds the pipe open: %v", err)
	}
}

func TestFailedChangeSetCommandStopsChild(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()

	cmd := exec.Command("/bin/sh", "-c", `
		(while [ ! -f release ]; do sleep 0.01; done) &
		exit 7
	`)
	cmd.Dir = t.TempDir()
	cmd.ExtraFiles = []*os.File{writer}
	cmd.WaitDelay = 50 * time.Millisecond
	t.Cleanup(func() { _ = os.WriteFile(filepath.Join(cmd.Dir, "release"), nil, 0600) })

	_, err = runChangeSetCommand(t.Context(), cmd, changeSetCleanupGrace)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 {
		t.Fatalf("expected CDK exit status 7, got %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := reader.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("CDK's child still holds the pipe open: %v", err)
	}
}

func TestCanceledChangeSetPreviewWaitsForCleanup(t *testing.T) {
	project := t.TempDir()
	bin := filepath.Join(project, "node_modules", ".bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "cdk.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	cdkFixture, err := os.ReadFile("../../../testdata/cdk/change-set-preflight.sh")
	if err != nil {
		t.Fatal(err)
	}
	awsFixture, err := os.ReadFile("../../../testdata/cdk/describe-stacks.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "aws"), awsFixture, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", project+string(os.PathListSeparator)+os.Getenv("PATH"))
	cdk := `#!/bin/sh
set -eu
` + string(cdkFixture) + `test "$4" = --method=change-set
case "${11}" in --change-set-name=laytrace-diff-?*) ;; *) exit 5 ;; esac
printf '%s' "${11#*=}" > started
while [ ! -f finish ]; do sleep 0.01; done
mv started cleaned
`
	if err := os.WriteFile(filepath.Join(bin, "cdk"), []byte(cdk), 0700); err != nil {
		t.Fatal(err)
	}
	finish := filepath.Join(project, "finish")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := (Adapter{directory: project, diffMethod: "change-set"}).Preview(ctx, nil, nil)
		done <- err
	}()
	t.Cleanup(func() {
		cancel()
		_ = os.WriteFile(finish, nil, 0600)
	})

	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	timeout := time.After(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(project, "started")); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("preview exited before creating a change set: %v", err)
		case <-timeout:
			t.Fatal("preview did not create a change set")
		case <-tick.C:
		}
	}
	cancel()
	select {
	case err := <-done:
		t.Fatalf("preview exited before cleanup: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := os.WriteFile(finish, nil, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "CDK diff was canceled") || strings.Contains(err.Error(), "cleanup could not be confirmed") {
			t.Fatalf("expected cancellation after successful cleanup, got %v", err)
		}
	case <-timeout:
		t.Fatal("preview did not return after cleanup")
	}
	if _, err := os.Stat(filepath.Join(project, "cleaned")); err != nil {
		t.Fatalf("CDK did not clean up the change set: %v", err)
	}
}
