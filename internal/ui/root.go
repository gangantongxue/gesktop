package desktopui

import (
	_ "embed"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 两套菜单图标分别用于浅色和深色背景，均只解析一次。
//
//go:embed assets/menu-black.svg
var menuBlackSVG []byte

//go:embed assets/menu-white.svg
var menuWhiteSVG []byte

var (
	menuBlack = ui.MustParseSVG(menuBlackSVG)
	menuWhite = ui.MustParseSVG(menuWhiteSVG)
)

// Root 绘制全屏桌面：顶部状态栏与中间的占位内容。
func Root(c *ui.Context) {
	t := c.Theme()

	// 主题决定当前底色，选用相应颜色的图标，避免图标与背景同色。
	menuIcon := menuBlack
	if t.Dark {
		menuIcon = menuWhite
	}

	ui.Column(c).Fill().Children(func() {
		// 顶部状态栏：左端的图标按钮打开应用菜单，作为唯一的退出入口。
		ui.Row(c).FillWidth().Height(32).Padding(0, 8).
			Background(t.Surface).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
			menu := ui.ButtonBase(c).Label("主菜单").Tooltip("主菜单").Padding(4).Radius(6).Children(func() {
				ui.Image(c, menuIcon).Size(18, 18)
			})
			if menu.Hovered() {
				menu.Background(t.SurfaceHover)
			}
			menu.PopoverMenuButton(func(m *ui.Menu) {
				if m.Item("退出 Gesktop").Chosen() {
					mygo.App.Quit()
				}
			})
		})

		// 内容区暂时保留第一阶段的占位界面。
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, "Gesktop").FontSize(32).Bold()
			ui.Text(c, "Native UI · 全屏桌面原型").FontSize(14)
		})
	})
}
