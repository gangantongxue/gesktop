//go:build !windows

package taskbar

import "os/exec"

func configureGuardCmd(*exec.Cmd) {}
