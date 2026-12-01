//go:build windows

package system

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var shell32System = windows.NewLazySystemDLL("shell32.dll")
var procShellExecuteW = shell32System.NewProc("ShellExecuteW")

var swShow = 1 // SW_SHOWNORMAL

func openSettings(page string) error {
	uri := map[string]string{
		"":              "ms-settings:",
		"wifi":          "ms-settings:network-wifi",
		"bluetooth":     "ms-settings:bluetooth",
		"airplane":      "ms-settings:network-airplanemode",
		"nightlight":    "ms-settings:display-nightlight",
		"display":       "ms-settings:display",
		"sound":         "ms-settings:sound",
		"notifications": "ms-settings:notifications",
		"power":         "ms-settings:power-and-battery",
		"focus":         "ms-settings:quietmomentshome",
		"privacy":       "ms-settings:privacy",
	}[page]
	if uri == "" {
		uri = "ms-settings:"
	}
	verb, _ := windows.UTF16PtrFromString("open")
	target, _ := windows.UTF16PtrFromString(uri)
	r0, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0, 0,
		uintptr(swShow),
	)
	if r0 <= 32 {
		return fmt.Errorf("ShellExecute %s failed: %d", uri, r0)
	}
	return nil
}
