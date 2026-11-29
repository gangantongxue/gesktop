package desktopui

import (
	_ "embed"
	"runtime/debug"

	"gesktop/internal/ui/components"
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// devGCItem 暴露开发阶段的手动 GC 入口，用来观察 GC 后的真实内存占用。
// 发布前删除此常量以及主菜单里的「触发 GC（开发）」菜单项。
const devGCItem = true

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

// Root 绘制全屏桌面：先画系统壁纸，再在其上放液态玻璃状态栏。
// 玻璃采样的是窗口内已绘制的像素，所以状态栏必须在壁纸之后构建。
func Root(c *ui.Context) {
	// 先注册并套用全局字体，后面创建的菜单、提示都会继承它。
	applyFont(c)
	drawWallpaper(c)

	t := c.Theme()

	// 主题决定菜单图标配色，避免图标与背景同色。
	menuIcon := menuBlack
	if t.Dark {
		menuIcon = menuWhite
	}

	const barRadius = 10
	barSpec := components.ToolbarSpec()
	// 状态栏贴住屏幕顶部：上边两角保持直角，只有下边两角为圆角。
	// 小尺寸 pane 下 mygo 的 Clarity 不参与调色，用 Clear 材质让壁纸透出来，
	// 避免 Regular 的磨砂把状态栏染白。低透明度白色 Tint 只轻微抬亮玻璃，
	// 让黑色图标在任何壁纸上都保有对比度，同时保留壁纸纹理。
	barSpec.Style = glass.Clear
	barSpec.Tint = ui.RGBA(255, 255, 255, 0.3)
	barSpec.Radius = barRadius

	// 菜单面板沿用同一套材质与 Tint，展开后与状态栏的通透度一致。
	menuSpec := components.PanelSpec()
	menuSpec.Style = glass.Clear
	menuSpec.Tint = ui.RGBA(255, 255, 255, 0.3)

	ui.Column(c).Fill().Children(func() {
		// 顶部状态栏是一块静止的玻璃表面，采样下方已绘制的系统壁纸。
		// 左右留 8 的内边距，图标不贴屏幕边缘。
		components.GlassSurface(c, barSpec, func(c *ui.Context) {
			// 表面内部不画常驻描边/填充，只在悬停时给浅高亮，避免再出现一层框。
			// Column 的子元素默认横向拉伸；AlignSelf(Start) 让按钮按内容宽度靠左。
			// SVG 原生尺寸是 24，按原尺寸显示更清晰。
			menu := components.GlassIconButton(c, menuIcon, 24, "主菜单", "主菜单", ui.Start)
			components.GlassMenuButton(c, menu, menuSpec, func(m *ui.Menu) {
				if m.Item("刷新背景").Chosen() {
					// 手动刷新：重新读取系统设置后请求一帧，不影响静息时的绘制成本。
					wallpaper.Refresh()
					c.Invalidate()
				}
				if devGCItem && m.Item("触发 GC（开发）").Chosen() {
					// FreeOSMemory 会先执行一次 GC，再把空闲内存归还给系统，
					// 这样任务管理器里看到的是 GC 后的真实占用。
					debug.FreeOSMemory()
				}
				if m.Item("退出 Gesktop").Chosen() {
					mygo.App.Quit()
				}
			}, func(item ui.Element) {
				// 菜单文字从默认 400 提到 500：拉丁用 JetBrains Mono Medium，
				// 中文回退到 Sarasa Mono SC SemiBold，整体略粗但不显笨重。
				item.FontWeight(500)
			})
		}).FillWidth().Height(32).Radius(0, 0, barRadius, barRadius).Padding(0, 8).
			Justify(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	})
}
