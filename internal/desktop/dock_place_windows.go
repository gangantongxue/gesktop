//go:build windows

package desktop

import (
	"gesktop/internal/dock"

	"github.com/egoist/mygo"
)

func dockHeightPx(dpi uint32) int32 {
	if dpi == 0 {
		dpi = 96
	}
	return mulDiv(int32(DockWindowHeightDIP()), int32(dpi), 96)
}

// prepareDockWindow 去掉 DWM 的窗口圆角与外框，让 Dock 只保留玻璃自绘的圆角。
// 与 flyout 使用同一处理：Dock 透明区域不能出现静止的系统边框。
func prepareDockWindow(win *mygo.Window) {
	prepareMenuWindow(win)
}

// PlaceDock 把 Dock 窗口放到主屏底部居中，并调整到给定宽度。
// 只移动与改尺寸，不主动显示；显示由调用方用 ShowInactive 控制。
func PlaceDock(win *mygo.Window, mon Monitor, widthDIP float32) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		scale := float64(mon.DPI) / 96
		if scale <= 0 {
			scale = 1
		}
		widthPx := int32(float64(widthDIP)*scale + 0.5)
		heightPx := dockHeightPx(mon.DPI)
		x := mon.Monitor.Left + (mon.Monitor.Width()-widthPx)/2
		y := mon.Monitor.Bottom - int32(float64(dock.BottomMarginDIP)*scale+0.5) - heightPx
		setWindowPos(hwnd, hwndTopmost, x, y, widthPx, heightPx, swpNoActivate)
	})
}
