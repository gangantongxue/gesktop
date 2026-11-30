package desktopui

import (
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo/ui"
)

// WallpaperRoot 只绘制壁纸；顶栏已拆到独立窗口，桌面窗口不再承担状态栏。
func WallpaperRoot(c *ui.Context) {
	width, height := c.Size()
	bg := wallpaper.Current()
	// 先释放上一帧已上传的像素，再给当前帧安排释放，避免同帧释放尚未上传的图片。
	defer func() {
		bg.ReleaseIfScheduled()
		bg.ScheduleRelease(c)
	}()
	drawBackground(c, bg, width, height)
}

// drawBackground 在给定的逻辑矩形里按系统摆放方式绘制背景。
// 顶栏窗口只需要屏幕顶部 32 DIP，因此传入完整屏幕尺寸后由窗口自行裁剪。
func drawBackground(c *ui.Context, bg *wallpaper.Snapshot, width, height float32) {
	drawBackgroundAt(c, bg, 0, 0, width, height)
}

// drawBackgroundAt 从屏幕坐标 (x, y) 开始绘制整屏壁纸，供独立 flyout 裁剪
// 与屏幕位置对应的壁纸区域。x/y 通常为负的 flyout 屏幕坐标。
func drawBackgroundAt(c *ui.Context, bg *wallpaper.Snapshot, x, y, width, height float32) {
	if width <= 0 || height <= 0 {
		return
	}
	if bg.Bitmap == nil {
		ui.Box(c).Absolute().Left(x).Top(y).Size(width, height).
			Background(bg.Color).ZIndex(-1)
		return
	}
	if bg.Tile {
		ui.Box(c).Absolute().Left(x).Top(y).Size(width, height).
			Material(tileWallpaper{bitmap: bg.Bitmap}).ZIndex(-1)
		return
	}
	ui.Image(c, bg.Bitmap).Absolute().Left(x).Top(y).Size(width, height).
		Fit(bg.Fit).ZIndex(-1)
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
