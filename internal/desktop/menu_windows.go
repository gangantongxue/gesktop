//go:build windows

package desktop

import (
	"time"
	"unsafe"

	"github.com/egoist/mygo"
)

// focusForMenu 尝试让顶栏成为前台，从而允许 focusable flyout 取得键盘。
// 顶栏带 WS_EX_NOACTIVATE，SetForegroundWindow 可能被系统拒绝；失败时
// flyout 仍可显示，只是键盘可能需要回退到可聚焦顶栏方案。
func focusForMenu(parent *mygo.Window) {
	if parent == nil {
		return
	}
	hwnd := parent.NativeHandle()
	if hwnd != 0 {
		procSetForegroundWindow.Call(hwnd)
	}
}

var (
	procGetAsyncKeyState = user32Desktop.NewProc("GetAsyncKeyState")
	procGetCursorPos     = user32Desktop.NewProc("GetCursorPos")
)

type cursorPoint struct{ X, Y int32 }

const (
	vkLButton = 0x01
	vkRButton = 0x02
	vkMButton = 0x04
)

// watchMenuClicks 在菜单打开期间检测菜单外的真实鼠标按下。
// MyGo 的 focusable flyout 只会因焦点变化关闭；顶栏、桌面和其他非激活窗口
// 的点击不会触发焦点变化，所以这里用一个短生命周期的轮询兜底。
func watchMenuClicks(hwnd uintptr, done <-chan struct{}, onOutside func()) {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	wasDown := mouseButtonDown()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			down := mouseButtonDown()
			if down && !wasDown && !cursorInWindow(hwnd) {
				onOutside()
			}
			wasDown = down
		}
	}
}

func mouseButtonDown() bool {
	for _, vk := range []uintptr{vkLButton, vkRButton, vkMButton} {
		ret, _, _ := procGetAsyncKeyState.Call(vk)
		if ret&0x8000 != 0 {
			return true
		}
	}
	return false
}

func cursorInWindow(hwnd uintptr) bool {
	r := windowRect(hwnd)
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return false
	}
	var p cursorPoint
	if ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p))); ret == 0 {
		return false
	}
	return p.X >= r.Left && p.X < r.Right && p.Y >= r.Top && p.Y < r.Bottom
}
