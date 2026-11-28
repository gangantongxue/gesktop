//go:build windows

package taskbar

import (
	"golang.org/x/sys/windows"
)

func isProcessAlive(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	return handle != 0
}

// waitForProcessExit 持有进程句柄等待，避免 PID 被复用后误判退出。
func waitForProcessExit(pid int) <-chan struct{} {
	done := make(chan struct{})
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		close(done)
		return done
	}
	go func() {
		defer windows.CloseHandle(handle)
		windows.WaitForSingleObject(handle, windows.INFINITE)
		close(done)
	}()
	return done
}
