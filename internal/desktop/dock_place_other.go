//go:build !windows

package desktop

import "github.com/egoist/mygo"

// prepareDockWindow 在非 Windows 平台没有系统圆角需要覆盖。
func prepareDockWindow(win *mygo.Window) {}

// PlaceDock 在非 Windows 平台用 MyGo 的 DIP 坐标放置 Dock。
func PlaceDock(win *mygo.Window, mon Monitor, widthDIP float32) {
	if win == nil {
		return
	}
	x, y := DockOrigin(mon, widthDIP)
	win.SetBounds(mygo.Rectangle{
		X:      int(x + 0.5),
		Y:      int(y + 0.5),
		Width:  int(widthDIP + 0.5),
		Height: DockWindowHeightDIP(),
	})
}
