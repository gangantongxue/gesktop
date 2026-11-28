package desktopui

import "github.com/egoist/mygo/ui"

// Root 是第一阶段的最小占位界面，用于验证 Native UI 渲染。
func Root(c *ui.Context) {
	ui.Column(c).Fill().Center().Children(func() {
		ui.Text(c, "Gesktop").FontSize(32).Bold()
		ui.Text(c, "Native UI · 全屏桌面原型").FontSize(14)
	})
}
