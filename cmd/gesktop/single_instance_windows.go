//go:build windows

package main

import (
	"errors"
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"
)

var singleInstanceHandle windows.Handle

const (
	mbOK              = 0x00000000
	mbIconInformation = 0x00000040
	mbSetForeground   = 0x00010000
)

var (
	user32Main     = windows.NewLazySystemDLL("user32.dll")
	procMessageBox = user32Main.NewProc("MessageBoxW")
)

// acquireSingleInstance 用 Local\Gesktop 命名 mutex 防止两个实例互相抢任务栏状态。
// guard 和 --restore 不经过这里，因此不会被主实例挡住。
func acquireSingleInstance() bool {
	name, err := windows.UTF16PtrFromString(`Local\Gesktop`)
	if err != nil {
		slog.Error("encode single instance mutex name", "err", err)
		return true
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if handle != 0 {
			windows.CloseHandle(handle)
		}
		return false
	}
	if err != nil {
		slog.Error("create single instance mutex", "err", err)
		return true
	}
	singleInstanceHandle = handle
	return true
}

func notifyAlreadyRunning() {
	title, _ := windows.UTF16PtrFromString("Gesktop")
	text, _ := windows.UTF16PtrFromString("Gesktop 已在运行。")
	procMessageBox.Call(
		0,
		uintptr(unsafe.Pointer(text)),
		uintptr(unsafe.Pointer(title)),
		mbOK|mbIconInformation|mbSetForeground,
	)
}
