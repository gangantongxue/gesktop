package desktopui

import (
	_ "embed"

	"gesktop/internal/wallpaper"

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

// drawWallpaper 先画系统背景，后画的菜单和文字自然位于其上方。
func drawWallpaper(c *ui.Context) {
	bg := wallpaper.Current()
	// 先释放上一帧已上传的像素，再给当前帧安排释放，避免同帧释放尚未上传的图片。
	defer func() {
		bg.ReleaseIfScheduled()
		bg.ScheduleRelease(c)
	}()

	// 负 z-index 让背景位于流内控件下方；Absolute 默认会盖住状态栏并拦截点击。
	if bg.Bitmap == nil {
		ui.Box(c).Absolute().Fill().Background(bg.Color).ZIndex(-1)
		return
	}
	if bg.Tile {
		ui.Box(c).Absolute().Fill().Material(tileWallpaper{bitmap: bg.Bitmap}).ZIndex(-1)
		return
	}
	ui.Image(c, bg.Bitmap).Absolute().Fill().Fit(bg.Fit).ZIndex(-1)
}

// tileWallpaper 按图片的物理像素尺寸平铺，贴近 Windows 的「平铺」效果。
type tileWallpaper struct{ bitmap *ui.Bitmap }

func (m tileWallpaper) PaintMaterial(p *ui.Painter, box ui.Rect, _ [4]float32) {
	w, h := ui.ImageSize(m.bitmap)
	if scale := p.Scale(); scale > 0 {
		w /= scale
		h /= scale
	}
	if w <= 0 || h <= 0 {
		return
	}
	p.Clip(box, 0, func() {
		for y := box.Y; y < box.Y+box.H; y += h {
			for x := box.X; x < box.X+box.W; x += w {
				p.Image(m.bitmap, ui.Rect{X: x, Y: y, W: w, H: h}, ui.FillBox)
			}
		}
	})
}

// Root 绘制全屏桌面：背景位于状态栏下方，菜单可手动刷新背景。
func Root(c *ui.Context) {
	drawWallpaper(c)

	t := c.Theme()

	// 主题决定菜单控件配色，选用相应颜色的图标，避免图标与背景同色。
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
				if m.Item("刷新背景").Chosen() {
					// 手动刷新：重新读取系统设置后请求一帧，不影响静息时的绘制成本。
					wallpaper.Refresh()
					c.Invalidate()
				}
				if m.Item("退出 Gesktop").Chosen() {
					mygo.App.Quit()
				}
			})
		})
	})
}
