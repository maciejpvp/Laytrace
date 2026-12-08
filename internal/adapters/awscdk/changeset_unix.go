//go:build unix

package awscdk

import (
	"os/exec"
	"syscall"
)

func startChangeSetCommand(cmd *exec.Cmd) (terminate func() error, release func(), err error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	return func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }, func() {}, nil
}
