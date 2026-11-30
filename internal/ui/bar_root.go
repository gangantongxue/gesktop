package desktopui

import (
	_ "embed"

	"gesktop/internal/ui/components"
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo/plugins/glass"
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

// BarView 是独立顶栏窗口的视图状态。
// ScreenW/ScreenH 是完整屏幕的 DIP 尺寸，用来从壁纸中裁出顶部一条；
// 只在主线程读写，不需要加锁。
type BarView struct {
	ScreenW float32
	ScreenH float32
	OnMenu  func(ui.Rect)
}

// Render 绘制壁纸顶部裁剪和液态玻璃顶栏。
func (v *BarView) Render(c *ui.Context) {
	applyFont(c)

	width, height := v.ScreenW, v.ScreenH
	if width <= 0 || height <= 0 {
		width, height = c.Size()
		if height < BarHeightDIP {
			height = BarHeightDIP
		}
	}
	drawBackground(c, wallpaper.Current(), width, height)

	t := c.Theme()
	menuIcon := menuBlack
	if t.Dark {
		menuIcon = menuWhite
	}

	barSpec := components.ToolbarSpec()
	// 状态栏贴住屏幕顶部：上边两角保持直角，只有下边两角为圆角。
	// Clear 材质让壁纸透出来，低透明度白色 Tint 只轻微抬亮玻璃。
	barSpec.Style = glass.Clear
	barSpec.Tint = ui.RGBA(255, 255, 255, 0.3)
	barSpec.Radius = 10

	ui.Column(c).Fill().Children(func() {
		components.GlassSurface(c, barSpec, func(c *ui.Context) {
			menu := components.GlassIconButton(c, menuIcon, 24, "主菜单", "主菜单", ui.Start)
			if menu.Clicked() && v.OnMenu != nil {
				v.OnMenu(menu.Bounds())
			}
		}).FillWidth().Height(BarHeightDIP).Radius(0, 0, 10, 10).Padding(0, 8).
			Justify(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	})
}

// BarHeightDIP 是顶栏的逻辑高度，与 desktop.BarHeightDIP 保持一致。
const BarHeightDIP = 32
