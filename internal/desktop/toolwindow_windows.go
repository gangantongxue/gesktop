//go:build windows

package desktop

import "github.com/egoist/mygo"

func makeToolWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		ex := windowLongPtr(hwnd, gwlExStyle)
		setWindowLongPtr(hwnd, gwlExStyle, ex|wsExToolWindow)
		// 样式变更在窗口下一次 reposition 后生效，这里显式刷新框架。
		setWindowPos(hwnd, 0, 0, 0, 0, 0,
			swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	})
}
