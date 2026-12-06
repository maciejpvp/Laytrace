//go:build unix

package awscdk

import (
	"os/exec"
	"syscall"
)

func isolateChangeSetCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
