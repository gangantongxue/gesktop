//go:build windows

package taskbar

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureGuardCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}
