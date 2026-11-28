package desktop

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// NewWindow 创建 Gesktop 主桌面窗口。
// 这里只负责窗口形态；任务栏由 internal/taskbar 独立管理。
func NewWindow(view func(*ui.Context)) *mygo.Window {
	return mygo.NewWindow(mygo.WindowOptions{
		Title:   "Gesktop",
		Content: ui.View(view),

		Frameless:       true,
		FullScreen:      true,
		SkipTaskbar:     true,
		AutoHideMenuBar: true,

		// 桌面层必须允许应用和游戏覆盖，不能置顶。
		AlwaysOnTop: false,

		DisableResize:   true,
		DisableMove:     true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableClose:    true,

		BackgroundColor: "#000000",
	})
}
