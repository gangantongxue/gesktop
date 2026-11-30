package desktop

import (
	"github.com/egoist/mygo"
)

// NewWallpaperWindow 创建沉底的壁纸窗口。
// 窗口先以隐藏状态创建，加上工具窗口样式后再以不激活方式显示，
// 这样既不会出现在 Alt+Tab，也不会在启动时抢前台。
func NewWallpaperWindow(content mygo.Content) *mygo.Window {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:   "Gesktop",
		Content: content,

		Frameless:       true,
		FullScreen:      true,
		Hidden:          true,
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

	// 先加工具窗口样式再显示，避免壁纸窗口出现在 Alt+Tab。
	makeToolWindow(win)
	// 无激活窗口显示时仍会被插到已有窗口之前；启动时沉到桌面层，
	// 让已打开的应用保持在上层。运行期间由 WM_WINDOWPOSCHANGED 子类化保持。
	lowerToDesktopLayer(win)
	forceBottomMost(win)
	win.ShowInactive()
	return win
}
