// Package preview formats safe diagnostics for provider processes.
package preview

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// Tail retains only the end of provider stderr for diagnostic matching.
type Tail []byte

func (tail *Tail) Write(data []byte) (int, error) {
	const limit = 16 * 1024
	if len(data) >= limit {
		*tail = append((*tail)[:0], data[len(data)-limit:]...)
	} else {
		if excess := len(*tail) + len(data) - limit; excess > 0 {
			*tail = (*tail)[:copy(*tail, (*tail)[excess:])]
		}
		*tail = append(*tail, data...)
	}
	return len(data), nil
}

// CommandError reports process state without including arguments or raw diagnostics.
func CommandError(ctx context.Context, err error, action, retry, hint string) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s timed out. %s", action, retry)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%s was canceled. %s", action, retry)
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return fmt.Errorf("Could not start %s. %s", action, retry)
	}
	if exit.ExitCode() < 0 {
		return fmt.Errorf("%s was interrupted. %s", action, retry)
	}
	if hint == "" {
		hint = retry
	}
	return fmt.Errorf("%s failed (exit %d). %s", action, exit.ExitCode(), hint)
}
