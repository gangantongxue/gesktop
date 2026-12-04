package desktop

import (
	"gesktop/internal/dock"

	"github.com/egoist/mygo"
)

// DockWindowHeightDIP 是 Dock 窗口的逻辑高度：玻璃表面加上方透明余量。
func DockWindowHeightDIP() int { return dock.HeightDIP + dock.WindowHeadroomDIP }

// NewDockWindow 创建置顶、无焦点、透明悬浮的 Dock 窗口。
// 窗口本身不注册 AppBar、不预留底部工作区；玻璃材质与顶栏共用同一条管线。
func NewDockWindow(content mygo.Content) *mygo.Window {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:   "Gesktop Dock",
		Content: content,

		Frameless: true,
		Hidden:    true,
		Width:     int(dock.WindowWidth(0, 0)),
		Height:    DockWindowHeightDIP(),

		Panel:        true,
		DisableFocus: true,
		AlwaysOnTop:  true,
		SkipTaskbar:  true,

		// 透明背景让玻璃表面之外的余量透出桌面，悬停放大的图标也不会
		// 被一块不透明的窗口底色托住。
		Transparent:     true,
		BackgroundColor: "#00000000",

		DisableResize:   true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableClose:    true,
		DisableShadow:   true,
		// 不设 DisableMove：mygo 会给不可移动的窗口强制 SWP_NOMOVE，
		// PlaceDock 就无法把 Dock 移到底部居中。窗口无标题栏、内容里
		// 也没有拖动逻辑，用户仍然拖不走它。
	})
	prepareDockWindow(win)
	win.Hide()
	return win
}

// DockOrigin 返回 Dock 窗口左上角在屏幕 DIP 坐标系中的位置。
// 主屏左上角为 (0, 0)，与顶栏绘制壁纸时使用的坐标一致。
func DockOrigin(mon Monitor, widthDIP float32) (x, y float32) {
	scale := float64(mon.DPI) / 96
	if scale <= 0 {
		scale = 1
	}
	localX := (mon.ScreenWidthDIP() - widthDIP) / 2
	localY := mon.ScreenHeightDIP() - dock.BottomMarginDIP - float32(DockWindowHeightDIP())
	return float32(float64(mon.Monitor.Left)/scale) + localX,
		float32(float64(mon.Monitor.Top)/scale) + localY
}
