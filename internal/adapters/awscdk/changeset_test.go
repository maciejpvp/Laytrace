//go:build unix

package awscdk

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCanceledChangeSetPreviewWaitsForCleanup(t *testing.T) {
	project := t.TempDir()
	bin := filepath.Join(project, "node_modules", ".bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "cdk.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	const cdk = `#!/bin/sh
set -eu
test "$4" = --method=change-set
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
