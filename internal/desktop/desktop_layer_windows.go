//go:build windows

package desktop

import (
	"log/slog"
	"syscall"

	"github.com/egoist/mygo"
)

const (
	hwndBottom = uintptr(1) // HWND_BOTTOM，Win32 的普通窗口最底层插入位置

	swpNoSize     = 0x0001
	swpNoMove     = 0x0002
	swpNoActivate = 0x0010
)

var user32DesktopLayer = syscall.NewLazyDLL("user32.dll")

var procSetWindowPosDesktopLayer = user32DesktopLayer.NewProc("SetWindowPos")

// lowerToDesktopLayer 把桌面窗口放到普通窗口之下、Explorer 桌面层之上。
// ShowInactive 仍会把新窗口插到已有窗口前面，因此启动时只需要沉底一次；
// 不做周期性下沉，避免 z-order 抖动或遮住桌面层。
func lowerToDesktopLayer(win *mygo.Window) {
	if win == nil {
		return
	}

	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		if err := procSetWindowPosDesktopLayer.Find(); err != nil {
			slog.Warn("set desktop window to bottom", "err", err)
			return
		}
		procSetWindowPosDesktopLayer.Call(hwnd, hwndBottom, 0, 0, 0, 0,
			swpNoSize|swpNoMove|swpNoActivate)
	})
}
