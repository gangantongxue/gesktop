package desktopui

import (
	"gesktop/internal/ui/components"
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// ContentPopupView 是通用弹层视图：复用主菜单的玻璃截图、Genie 吸入动画和
// Esc 关闭逻辑，内容由 Build 回调提供。
type ContentPopupView struct {
	Backdrop *MenuBackdrop
	// AnchorX/AnchorY 是触发按钮相对 flyout 的局部坐标，用于 Genie 收束点。
	AnchorX, AnchorY float32
	Position         func() (x, y float32)
	OnClose          func()
	OnDispose        func()
	// Build 在玻璃面板内绘制具体内容。
	Build func(*ui.Context)

	repaint   func()
	genie     *components.GenieState
	start     bool
	started   bool
	closing   bool
	closeSent bool
}

// SetRepaint 设置面板内容需要的重绘函数。
func (v *ContentPopupView) SetRepaint(fn func()) { v.repaint = fn }

// Repaint 请求 flyout 重绘；面板内容在后台完成任务后调用。
func (v *ContentPopupView) Repaint() {
	if v != nil && v.repaint != nil {
		v.repaint()
	}
}

// Stop 停止面板后台任务，在 flyout 关闭时调用。
func (v *ContentPopupView) Stop() {
	if v != nil && v.OnDispose != nil {
		v.OnDispose()
		v.OnDispose = nil
	}
}

func (v *ContentPopupView) Begin() {
	if v == nil || v.start {
		return
	}
	v.start, v.started, v.closeSent = true, false, false
	v.closing, v.genie = false, nil
}

func (v *ContentPopupView) RequestClose(c *ui.Context) {
	if v == nil || v.closing {
		return
	}
	v.closing = true
	if v.genie != nil {
		v.genie.BeginClose()
	}
	if c != nil {
		c.Invalidate()
	}
}

func (v *ContentPopupView) Render(c *ui.Context) {
	applyFont(c)
	t := c.Theme()
	c.Root().Background(ui.Transparent)
	if !v.start {
		return
	}
	if v.Backdrop == nil {
		v.Backdrop = &MenuBackdrop{}
	}
	if v.Position != nil {
		v.Backdrop.X, v.Backdrop.Y = v.Position()
	}

	switch {
	case v.Backdrop.Image != nil && v.Backdrop.ImageW > 0:
		c.Root().Background(ui.Transparent)
		ui.Image(c, v.Backdrop.Image).Absolute().
			Left(v.Backdrop.ImageX-v.Backdrop.X).
			Top(v.Backdrop.ImageY-v.Backdrop.Y).
			Size(v.Backdrop.ImageW, v.Backdrop.ImageH).
			ZIndex(-1)
	case v.Backdrop.Image != nil:
		c.Root().Background(ui.Transparent)
		ui.Image(c, v.Backdrop.Image).Absolute().Fill().Fit(ui.FillBox).ZIndex(-1)
	case v.Backdrop.ScreenW > 0 && v.Backdrop.ScreenH > 0:
		drawBackgroundAt(c, wallpaper.Current(),
			-v.Backdrop.X, -v.Backdrop.Y,
			v.Backdrop.ScreenW, v.Backdrop.ScreenH,
		)
	default:
		c.Root().Background(t.Surface)
	}

	if v.genie == nil {
		v.genie = components.NewGenieState()
		if v.closing {
			v.genie.BeginClose()
		}
	}
	trigger := ui.Box(c).Key("popup-genie-anchor").Absolute().
		Left(v.AnchorX).Top(v.AnchorY).Size(1, 1)
	v.genie.BindTrigger(trigger)
	spec := components.DefaultGenieSpec()
	open := v.genie.Sync(trigger, true, spec)
	if !v.started {
		v.started = true
		if !v.closing {
			open = v.genie.Commit(trigger, open, spec)
		}
	}
	_ = open

	panel := ui.Box(c).Fill()
	components.GeniePanel(panel, v.genie, spec, popupGlassSpec(t))
	panel.Children(func() {
		if v.Build != nil {
			v.Build(c)
		}
	})

	if c.Shortcut(0, ui.KeyEscape) {
		v.RequestClose(c)
	}
	if v.closing && !v.closeSent && v.genie.Progress() >= 1 {
		v.closeSent = true
		if v.OnClose != nil {
			v.OnClose()
		}
	}
}

func popupGlassSpec(t *ui.Theme) components.Spec {
	s := components.PanelSpec()
	s.Style = glass.Clear
	if t.Dark {
		s.Tint = ui.RGBA(24, 26, 32, 0.74)
	} else {
		s.Tint = ui.RGBA(255, 255, 255, 0.70)
	}
	s.Radius = 0
	s.Padding = 0
	return s
}
