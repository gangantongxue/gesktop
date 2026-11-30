//go:build windows

package desktop

import (
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
)

// DWM_WINDOW_CORNER_PREFERENCE: DEFAULT=0, DONOTROUND=1, ROUND=2, ROUNDSMALL=3。
// MyGo 的 Panel 窗口会主动设置 DWMWCP_ROUND，顶栏因此四角都被 DWM 裁圆；
// 这里覆盖为 DONOTROUND，只保留 BarRoot 自己绘制的下方两个圆角。
const dwmwcpDoNotRound = 1

func squareBarCorners(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		pref := int32(dwmwcpDoNotRound)
		err := windows.DwmSetWindowAttribute(
			windows.HWND(hwnd),
			uint32(windows.DWMWA_WINDOW_CORNER_PREFERENCE),
			unsafe.Pointer(&pref),
			uint32(unsafe.Sizeof(pref)),
		)
		if err != nil {
			slog.Warn("disable top bar rounded window corners", "err", err)
		}
	})
}
