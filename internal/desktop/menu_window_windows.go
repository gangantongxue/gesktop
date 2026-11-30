//go:build windows

package desktop

import (
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
)

const (
	dwmwcpRound  = 2
	dwmColorNone = 0xFFFFFFFE
)

// prepareMenuWindow 去掉 flyout 的系统阴影/边框，仅保留 Genie 玻璃自身的 rim。
// 如果不做这一步，窗口的 CS_DROPSHADOW 会在整个 260x112 矩形周围留下一条
// 灰色边线；Genie 面板收缩时这条边线仍然存在，看起来像一个多余的外框。
func prepareMenuWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		round := int32(dwmwcpRound)
		if err := windows.DwmSetWindowAttribute(
			windows.HWND(hwnd),
			uint32(windows.DWMWA_WINDOW_CORNER_PREFERENCE),
			unsafe.Pointer(&round),
			uint32(unsafe.Sizeof(round)),
		); err != nil {
			slog.Warn("set flyout rounded corners", "err", err)
		}
		border := uint32(dwmColorNone)
		if err := windows.DwmSetWindowAttribute(
			windows.HWND(hwnd),
			uint32(windows.DWMWA_BORDER_COLOR),
			unsafe.Pointer(&border),
			uint32(unsafe.Sizeof(border)),
		); err != nil {
			slog.Warn("remove flyout border color", "err", err)
		}
	})
}
