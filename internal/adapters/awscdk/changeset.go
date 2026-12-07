package awscdk

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"
)

const changeSetCleanupGrace = 2 * time.Minute

func runChangeSetCommand(ctx context.Context, cmd *exec.Cmd, grace time.Duration) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	terminate, release, err := startChangeSetCommand(cmd)
	if err != nil {
		return nil, err
	}
	defer release()

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err = <-done:
	case <-ctx.Done():
		// CDK needs to stay alive long enough to finish its CloudFormation cleanup.
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case err = <-done:
		case <-timer.C:
			if terminate() != nil {
				_ = cmd.Process.Kill()
			}
			err = errors.Join(ctx.Err(), <-done)
			return output.Bytes(), err
		}
	}
	if err != nil {
		_ = terminate()
	}
	return output.Bytes(), err
}
