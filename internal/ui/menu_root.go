package desktopui

import (
	"runtime/debug"

	"gesktop/internal/ui/components"
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// devGCItem 暴露开发阶段的手动 GC 入口，用来观察 GC 后的真实内存占用。
// 发布前删除此常量以及菜单里的「触发 GC（开发）」菜单项。
const devGCItem = true

// MenuActions 是顶栏菜单项对应的主流程动作。
type MenuActions struct {
	RefreshWallpaper func()
	// DockEnabled 返回 Dock 当前是否显示，供「显示 Dock」菜单项画勾。
	DockEnabled func() bool
	// ToggleDock 切换 Dock 显示，返回切换后是否显示。
	ToggleDock func() bool
	Quit       func()
}

// MenuBackdrop 描述 flyout 的背景来源。
// 独立 flyout 无法直接采样桌面：优先使用打开前截取的屏幕区域，
// 截取失败时才回退到整屏壁纸裁剪。
type MenuBackdrop struct {
	ScreenW float32
	ScreenH float32
	X       float32
	Y       float32
	// Image 是 flyout 屏幕区域在打开前的截图。ImageW/H 为 0 时它与
	// flyout 内容同尺寸；否则它是更大区域，按 ImageX/ImageY 裁剪。
	Image  *ui.Bitmap
	ImageX float32
	ImageY float32
	ImageW float32
	ImageH float32
}

const (
	menuItemHeight = 32
	menuGap        = 2
	menuPadding    = 6
)

// MenuContentHeight 返回菜单项加内边距的实际高度。
func MenuContentHeight() int {
	items := 3
	if devGCItem {
		items = 4
	}
	return menuPadding*2 + items*menuItemHeight + (items-1)*menuGap
}

// MenuView 是顶栏菜单 flyout 的视图。
// Genie 动画、玻璃材质和关闭状态需要跨帧保存，因此不能每帧重建状态。
type MenuView struct {
	Actions  MenuActions
	Backdrop *MenuBackdrop
	// AnchorX 是菜单按钮相对 flyout 左边缘的大致横坐标，用于 Genie 收束点。
	AnchorX float32
	// Position 返回 flyout 当前屏幕位置（DIP）；每帧更新壁纸裁剪偏移。
	Position func() (x, y float32)
	// OnClose 在吸入动画结束后调用，由 flyout 控制器真正关闭窗口。
	OnClose func()

	genie     *components.GenieState
	start     bool
	started   bool
	closing   bool
	closeSent bool
}

// Begin 在 flyout 真正显示后启动入場动画。
// 隐藏窗口期间不创建 GenieState，避免动画在窗口可见前就跑到尾声。
func (v *MenuView) Begin() {
	if v == nil || v.start {
		return
	}
	v.start = true
	v.started = false
	v.genie = nil
}

// maybeClose 在菜单项点击后开始吸入动画；真正关闭由 Render 在动画结束时触发。
func (v *MenuView) RequestClose(c *ui.Context) {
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

func (v *MenuView) Render(c *ui.Context) {
	applyFont(c)
	t := c.Theme()
	c.Root().Background(ui.Transparent)

	// flyout 先以透明内容显示，BarMenu 调 Begin 后再开始 Genie 入场，
	// 否则动画可能在窗口可见前就播放完。
	if !v.start {
		return
	}

	if v.Backdrop == nil {
		v.Backdrop = &MenuBackdrop{}
	}
	if v.Backdrop.ScreenW <= 0 || v.Backdrop.ScreenH <= 0 {
		v.Backdrop.ScreenW = 260
		v.Backdrop.ScreenH = float32(MenuContentHeight())
	}
	if v.Position != nil {
		v.Backdrop.X, v.Backdrop.Y = v.Position()
	}

	switch {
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

	// 1x1 锚点只提供 Genie 收束位置；真正的菜单面板在它下面填充整个 flyout。
	trigger := ui.Box(c).Key("menu-genie-anchor").Absolute().
		Left(v.AnchorX).Top(0).Size(1, 1)
	v.genie.BindTrigger(trigger)
	open := v.genie.Sync(trigger, true, components.DefaultGenieSpec())
	if !v.started {
		v.started = true
		if !v.closing {
			open = v.genie.Commit(trigger, open, components.DefaultGenieSpec())
		}
	}
	_ = open

	panel := ui.Box(c).Fill()
	components.GeniePanel(panel, v.genie, components.DefaultGenieSpec(), menuGlassSpec())
	panel.Children(func() {
		ui.Column(c).Fill().Padding(menuPadding).Gap(menuGap).Children(func() {
			v.item(c, "刷新背景", func() {
				if v.Actions.RefreshWallpaper != nil {
					v.Actions.RefreshWallpaper()
				}
				v.RequestClose(c)
			})
			if devGCItem {
				v.item(c, "触发 GC（开发）", func() {
					// FreeOSMemory 会先执行一次 GC，再把空闲内存归还给系统，
					// 这样任务管理器里看到的是 GC 后的真实占用。
					debug.FreeOSMemory()
					v.RequestClose(c)
				})
			}
			if v.Actions.ToggleDock != nil {
				checked := false
				if v.Actions.DockEnabled != nil {
					checked = v.Actions.DockEnabled()
				}
				v.checkItem(c, "显示 Dock", checked, func() {
					v.Actions.ToggleDock()
					// 菜单高度随勾选不变，但仍要重绘一次让勾立即出现。
					v.RequestClose(c)
				})
			}
			v.item(c, "退出 Gesktop", func() {
				if v.Actions.Quit != nil {
					v.Actions.Quit()
				} else {
					mygo.App.Quit()
				}
			})
		})
	})

	// Esc 由菜单内容处理，先播完吸入动画，再让 BarMenu 真正关闭窗口。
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

func (v *MenuView) item(c *ui.Context, label string, action func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).FillWidth().Height(menuItemHeight).
		Padding(0, 10).Radius(8).Justify(ui.Start).TextColor(t.Text)
	// ButtonBase 只提供点击/焦点语义，不绘制 label；文字必须作为子元素。
	b.Children(func() {
		ui.Text(c, label).TextColor(t.Text).FontWeight(500)
	})
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	if b.Clicked() && action != nil {
		action()
	}
}

// checkItem 画一个可勾选的菜单项：勾在右侧，和系统菜单一致。
func (v *MenuView) checkItem(c *ui.Context, label string, checked bool, action func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).FillWidth().Height(menuItemHeight).
		Padding(0, 10).Radius(8).Justify(ui.SpaceBetween).TextColor(t.Text)
	b.Children(func() {
		ui.Text(c, label).TextColor(t.Text).FontWeight(500)
		if checked {
			ui.Image(c, iconCheck).Size(16, 16).TextColor(t.Text)
		}
	})
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	if b.Clicked() && action != nil {
		action()
	}
}

func menuGlassSpec() components.Spec {
	s := components.PanelSpec()
	s.Style = glass.Clear
	s.Tint = ui.RGBA(255, 255, 255, 0.3)
	s.Radius = 0
	s.Padding = 0
	return s
}
