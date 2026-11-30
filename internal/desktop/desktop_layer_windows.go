//go:build windows

package desktop

import (
	"log/slog"

	"github.com/egoist/mygo"
)

// lowerToDesktopLayer 把桌面窗口放到普通窗口之下、Explorer 桌面层之上。
// ShowInactive 仍会把新窗口插到已有窗口前面，因此启动时先沉底一次；
// 运行期间由 bottom_most_windows.go 的子类化持续保持。
func lowerToDesktopLayer(win *mygo.Window) {
	if win == nil {
		return
	}

	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		if !setWindowPos(hwnd, hwndBottom, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate) {
			slog.Warn("set desktop window to bottom")
		}
	})
}
