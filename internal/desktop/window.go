package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// NewWindow 创建 Gesktop 主桌面窗口。
// 这里只负责窗口形态；任务栏由 internal/taskbar 独立管理。
func NewWindow(view func(*ui.Context)) *mygo.Window {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:   "Gesktop",
		Content: ui.View(view),

		Frameless:       true,
		FullScreen:      true,
		SkipTaskbar:     true,
		AutoHideMenuBar: true,

		// 桌面层必须允许应用和游戏覆盖，不能置顶。
		AlwaysOnTop: false,

		// 点击桌面只接收鼠标事件，不激活、不抢前台。
		DisableFocus: true,

		DisableResize:   true,
		DisableMove:     true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableClose:    true,

		BackgroundColor: "#000000",
	})

	// 无激活窗口显示时仍会被插到已有窗口之前；启动时沉到桌面层，
	// 让已打开的应用保持在上层。
	lowerToDesktopLayer(win)
	return win
}
