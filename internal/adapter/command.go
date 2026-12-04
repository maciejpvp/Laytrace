package adapter

import (
	"context"
	"os/exec"
	"time"
)

// PreviewTimeout bounds a provider preview.
const PreviewTimeout = 10 * time.Minute

// CommandContext creates a provider command with a bounded wait for pipes.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.WaitDelay = 2 * time.Second
	return cmd
}
