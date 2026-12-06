package awscdk

import (
	"os/exec"
	"syscall"
)

func isolateChangeSetCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
