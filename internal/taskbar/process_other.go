//go:build !windows

package taskbar

import (
	"os"
	"syscall"
	"time"
)

func isProcessAlive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return process.Signal(syscall.Signal(0)) == nil
}

func waitForProcessExit(pid int) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		for isProcessAlive(pid) {
			time.Sleep(200 * time.Millisecond)
		}
		close(done)
	}()
	return done
}
