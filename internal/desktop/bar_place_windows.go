//go:build windows

package desktop

import "github.com/egoist/mygo"

// PlaceBarTop 把顶栏窗口放到主屏顶部；用于 --safe-mode（没有 AppBar 注册）。
func PlaceBarTop(win *mygo.Window, mon Monitor) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		height := barHeightPx(mon.DPI)
		setWindowPos(hwnd, hwndTopmost,
			mon.Monitor.Left, mon.Monitor.Top,
			mon.Monitor.Right-mon.Monitor.Left, height,
			swpNoActivate|swpShowWindow)
	})
}
