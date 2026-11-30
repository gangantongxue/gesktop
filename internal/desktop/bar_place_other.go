//go:build !windows

package desktop

import "github.com/egoist/mygo"

// PlaceBarTop 在非 Windows 平台用 MyGo 的 DIP 坐标放置顶栏。
func PlaceBarTop(win *mygo.Window, mon Monitor) {
	if win == nil {
		return
	}
	win.SetBounds(mygo.Rectangle{
		X:      0,
		Y:      0,
		Width:  int(mon.ScreenWidthDIP() + 0.5),
		Height: BarHeightDIP,
	})
}
