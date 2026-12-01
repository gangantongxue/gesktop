//go:build windows

package desktop

import (
	"fmt"

	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
)

// captureContentBackdrop 截取弹层附近的一块区域。自动高度弹层会在显示后
// 改变尺寸，因此不能只截当前 flyout 大小；这块区域按弹层位置裁剪使用。
func captureContentBackdrop(fly *mygo.Window, screenW, screenH float32) (desktopui.MenuBackdrop, error) {
	var backdrop desktopui.MenuBackdrop
	if fly == nil || fly.NativeHandle() == 0 {
		return backdrop, fmt.Errorf("missing flyout window")
	}
	bounds := fly.Bounds()
	winRect := windowRect(fly.NativeHandle())
	if bounds.Width <= 0 || bounds.Height <= 0 || winRect.Right <= winRect.Left || winRect.Bottom <= winRect.Top {
		return backdrop, fmt.Errorf("invalid flyout bounds")
	}
	scale := float64(winRect.Right-winRect.Left) / float64(bounds.Width)

	const margin = 12
	x := max(float32(bounds.X-margin), 0)
	y := max(float32(bounds.Y-margin), 0)
	w := float32(bounds.Width + margin*2)
	h := float32(max(bounds.Height+360, 900))
	if screenW > 0 {
		w = min(w, screenW-x)
	}
	if screenH > 0 {
		h = min(h, screenH-y)
	}
	if w <= 0 || h <= 0 {
		return backdrop, fmt.Errorf("invalid backdrop region")
	}
	px := int(float64(x) * scale)
	py := int(float64(y) * scale)
	pw := int(float64(w) * scale)
	ph := int(float64(h) * scale)
	image, err := captureRect(px, py, pw, ph)
	if err != nil {
		return backdrop, err
	}
	backdrop.Image = image
	backdrop.ImageX = x
	backdrop.ImageY = y
	backdrop.ImageW = w
	backdrop.ImageH = h
	return backdrop, nil
}
