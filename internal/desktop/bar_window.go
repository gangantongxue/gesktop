package desktop

import (
	"github.com/egoist/mygo"
)

// NewBarWindow 创建独立的 32 DIP 顶栏窗口。
// Panel 在 Windows 上提供 WS_EX_TOOLWINDOW | WS_EX_TOPMOST 并隐藏任务栏按钮；
// DisableFocus 让点击顶栏不抢当前应用的前台，只有菜单 flyout 会取得键盘。
func NewBarWindow(content mygo.Content, mon Monitor) *mygo.Window {
	width := int(mon.ScreenWidthDIP() + 0.5)
	if width <= 0 {
		width = 1280
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:   "Gesktop Bar",
		Content: content,

		Frameless: true,
		Hidden:    true,
		X:         0,
		Y:         0,
		Width:     width,
		Height:    BarHeightDIP,

		Panel:        true,
		DisableFocus: true,
		AlwaysOnTop:  true,
		SkipTaskbar:  true,

		// 先用 FullScreen 创建再退出：Windows 会按创建时的 caption 样式
		// 缓存最小窗口高度（150% DPI 下为 56px），仅 SetWindowPos 改不回 48px。
		// 进入/退出 full screen 会刷新这个缓存，之后 32 DIP 顶栏才能保持目标高度。
		FullScreen:        true,
		DisableFullScreen: false,

		DisableResize:   true,
		DisableMove:     true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableClose:    true,
		DisableShadow:   true,

		BackgroundColor: "#000000",
	})
	win.SetFullScreen(false)
	squareBarCorners(win)
	win.Hide()
	return win
}
