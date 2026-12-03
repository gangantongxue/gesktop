//go:build windows

package desktop

import (
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
)

const dwmColorNone = 0xFFFFFFFE

// prepareMenuWindow 去掉 flyout 的系统阴影/边框，仅保留 Genie 玻璃自身的 rim。
// 关键是关闭 DWM 圆角偏好：设成 DWMWCP_ROUND 时 DWM 会围绕整个窗口矩形投影，
// 而 Genie 只收缩面板内容，窗口矩形不动，于是动画中会留下一个静止的阴影外框。
// 面板圆角由玻璃材质自绘（Spec.Radius 缺省 14 DIP），toast 卡片自带 12 DIP
// 圆角，都不依赖 DWM 的窗口圆角。
func prepareMenuWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		corner := int32(dwmwcpDoNotRound)
		if err := windows.DwmSetWindowAttribute(
			windows.HWND(hwnd),
			uint32(windows.DWMWA_WINDOW_CORNER_PREFERENCE),
			unsafe.Pointer(&corner),
			uint32(unsafe.Sizeof(corner)),
		); err != nil {
			slog.Warn("disable flyout rounded corners", "err", err)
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
