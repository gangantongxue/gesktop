package desktop

import (
	"log/slog"
	"time"

	"gesktop/internal/sysinfo"
	"gesktop/internal/system"
	"gesktop/internal/topbar"
	"gesktop/internal/tray"
	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// PopupKind 标识当前打开的顶栏弹层类型。
type PopupKind uint8

const (
	PopupNone PopupKind = iota
	PopupMainMenu
	PopupCalendar
	PopupQuickSettings
	PopupWiFi
	PopupVolume
	PopupNotifications
	PopupTrayOverflow
)

// PopupView 是所有顶栏弹层视图需要实现的接口。
type PopupView interface {
	Begin()
	RequestClose(*ui.Context)
	Render(*ui.Context)
}

// PopupManager 统一管理顶栏所有 flyout：同一时间只开一个，处理锚点、玻璃截图、
// Genie 动画、点击外部关闭和快速切换。
type PopupManager struct {
	parent   *mygo.Window
	actions  desktopui.MenuActions
	config   topbar.Config
	snapshot func() sysinfo.Snapshot

	screenW, screenH float32
	kind             PopupKind
	flyout           *mygo.Window
	view             PopupView
	backdrop         desktopui.MenuBackdrop
	watchDone        chan struct{}
	suppressToggle   time.Time

	// 扩展托盘弹层的数据与动作：每帧读取，应用启停后内容自动更新。
	trayItems func() []tray.Item
	trayOpen  func(tray.Item)
	trayMenu  func(tray.Item)
}

func NewPopupManager(
	parent *mygo.Window,
	actions desktopui.MenuActions,
	config topbar.Config,
	snapshot func() sysinfo.Snapshot,
	screenW, screenH float32,
) *PopupManager {
	return &PopupManager{
		parent:   parent,
		actions:  actions,
		config:   config,
		snapshot: snapshot,
		screenW:  screenW,
		screenH:  screenH,
		backdrop: desktopui.MenuBackdrop{ScreenW: screenW, ScreenH: screenH},
	}
}

func (p *PopupManager) SetScreenSize(w, h float32) {
	if p == nil {
		return
	}
	p.screenW, p.screenH = w, h
	p.backdrop.ScreenW, p.backdrop.ScreenH = w, h
	if p.flyout != nil {
		p.flyout.Invalidate()
	}
}

func (p *PopupManager) IsOpen() bool { return p != nil && p.flyout != nil }

// Invalidate 让当前弹层在系统状态变化后重绘。
func (p *PopupManager) Invalidate() {
	if p != nil && p.flyout != nil {
		p.flyout.Invalidate()
	}
}
func (p *PopupManager) Kind() PopupKind {
	if p == nil {
		return PopupNone
	}
	return p.kind
}

// SetTraySource 设置扩展托盘弹层的数据与动作来源。items 每帧调用，
// 因此应用启停、固定/取消固定后弹层内容会自动更新。
func (p *PopupManager) SetTraySource(items func() []tray.Item, open, menu func(tray.Item)) {
	if p == nil {
		return
	}
	p.trayItems, p.trayOpen, p.trayMenu = items, open, menu
}

// ToggleTrayOverflow 打开或关闭扩展托盘弹层，anchor 是下箭头按钮的矩形。
func (p *PopupManager) ToggleTrayOverflow(anchor ui.Rect) {
	if p == nil || p.parent == nil {
		return
	}
	p.Toggle(PopupTrayOverflow, anchor)
}

// Toggle 打开或关闭指定类型的弹层。
func (p *PopupManager) Toggle(kind PopupKind, anchor ui.Rect) {
	if p == nil || p.parent == nil {
		return
	}
	if p.flyout != nil && p.kind == kind {
		p.closeAnimated()
		return
	}
	if p.flyout == nil && time.Now().Before(p.suppressToggle) {
		return
	}
	if p.flyout != nil {
		// 切换到另一个弹层：立即关掉旧的，避免两个 topmost flyout 互相遮挡。
		p.Close()
	}

	focusForMenu(p.parent)

	var view PopupView
	var width, height int
	var placement mygo.Placement
	switch kind {
	case PopupMainMenu:
		v := &desktopui.MenuView{
			Actions:  p.actions,
			Backdrop: &p.backdrop,
			AnchorX:  anchor.W * 0.5,
		}
		view = v
		width, height, placement = 260, desktopui.MenuContentHeight(), mygo.PlacementBottomStart
	case PopupCalendar:
		v := newContentPopup(&p.backdrop, anchor.W*0.5, 0, desktopui.BuildCalendar())
		view = v
		width, height, placement = 280, 300, mygo.PlacementBottom
	case PopupQuickSettings:
		v := newContentPopup(&p.backdrop, anchor.W*0.5, 0, nil)
		v.Build, v.OnDispose = desktopui.BuildQuickSettings(p.config.QuickSettings, p.snapshot, v.Repaint)
		view = v
		width, height, placement = 360, 360, mygo.PlacementBottomEnd
	case PopupWiFi:
		v := newContentPopup(&p.backdrop, anchor.W*0.5, 0, nil)
		panel := desktopui.NewWiFiPanel(p.snapshot, v.Repaint, func() {
			_ = system.OpenSettings("wifi")
		}, false)
		v.Build, v.OnDispose = panel.Build, panel.Stop
		view = v
		width, height, placement = 360, 420, mygo.PlacementBottomEnd
	case PopupVolume:
		v := newContentPopup(&p.backdrop, anchor.W*0.5, 0, desktopui.BuildVolumePanel(p.snapshot))
		view = v
		// 高度跟随内容：面板内边距 26+18 加上 56 高的音量瓦片。
		width, height, placement = 300, 100, mygo.PlacementBottomEnd
	case PopupNotifications:
		v := newContentPopup(&p.backdrop, anchor.W*0.5, 0, nil)
		v.Build, v.OnDispose = desktopui.BuildNotifications(v.Repaint)
		view = v
		width, height, placement = 320, 160, mygo.PlacementBottomEnd
	case PopupTrayOverflow:
		if p.trayItems == nil {
			return
		}
		v := newContentPopup(&p.backdrop, 0, 0, nil)
		// 点图标后激活应用并收起弹层；内容本身每帧从 p.trayItems 读最新列表。
		open := func(it tray.Item) {
			if p.trayOpen != nil {
				p.trayOpen(it)
			}
			if p.view != nil {
				p.view.RequestClose(nil)
			}
			if p.flyout != nil {
				p.flyout.Invalidate()
			}
		}
		v.Build = desktopui.BuildTrayOverflow(p.trayItems, open, p.trayMenu)
		view = v
		// 宽度由 8 列 × 28 DIP 格子加内边距算出，高度交给 FitContent。
		width, height, placement = 300, 76, mygo.PlacementBottomEnd
	default:
		return
	}

	// Genie 的收束点要落在触发按钮上：右对齐的弹层在右上角收束，
	// 居中的日历在顶部中心收束。此前所有内容弹层都用了 anchor.W/2，
	// 导致右对齐弹层从左上角吸入。
	anchorX := popupAnchorX(placement, width, anchor.W)
	switch v := view.(type) {
	case *desktopui.MenuView:
		v.AnchorX = anchorX
	case *desktopui.ContentPopupView:
		v.AnchorX = anchorX
	}

	p.open(kind, anchor, width, height, placement, view)
}

func popupAnchorX(placement mygo.Placement, width int, anchorWidth float32) float32 {
	switch placement {
	case mygo.PlacementBottomStart, mygo.PlacementTopStart:
		return anchorWidth * 0.5
	case mygo.PlacementBottomEnd, mygo.PlacementTopEnd:
		return float32(width) - anchorWidth*0.5
	default:
		return float32(width) * 0.5
	}
}

func newContentPopup(backdrop *desktopui.MenuBackdrop, anchorX, anchorY float32, build func(*ui.Context)) *desktopui.ContentPopupView {
	return &desktopui.ContentPopupView{
		Backdrop: backdrop,
		AnchorX:  anchorX,
		AnchorY:  anchorY,
		Build:    build,
	}
}

func (p *PopupManager) open(kind PopupKind, anchor ui.Rect, width, height int, placement mygo.Placement, view PopupView) {
	// 上一次弹层截屏不能复用：位置、尺寸和背后的画面都不同。
	p.backdrop = desktopui.MenuBackdrop{ScreenW: p.screenW, ScreenH: p.screenH}

	content, isContent := view.(*desktopui.ContentPopupView)
	fly := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent: p.parent,
		Anchor: mygo.Rectangle{
			X: int(anchor.X), Y: int(anchor.Y),
			Width: int(anchor.W), Height: int(anchor.H),
		},
		Placement:  placement,
		Gap:        4,
		Width:      width,
		Height:     height,
		FitContent: isContent,
		MinWidth:   width,
		MaxWidth:   width,
		MinHeight:  1,
		Focusable:  true,
		Shadow:     false,
		Hidden:     true,
		Content:    ui.View(view.Render),
	})
	p.flyout = fly
	p.kind = kind
	p.view = view

	if content != nil {
		content.SetRepaint(fly.Invalidate)
	}

	// 让视图能查询 flyout 当前位置，用于玻璃壁纸裁剪偏移。
	if v, ok := view.(*desktopui.MenuView); ok {
		v.Position = func() (float32, float32) {
			if fly == nil {
				return 0, 0
			}
			x, y := fly.Position()
			return float32(x), float32(y)
		}
		v.OnClose = func() { p.closeFlyoutAsync(fly) }
	} else if v, ok := view.(*desktopui.ContentPopupView); ok {
		v.Position = func() (float32, float32) {
			if fly == nil {
				return 0, 0
			}
			x, y := fly.Position()
			return float32(x), float32(y)
		}
		v.OnClose = func() { p.closeFlyoutAsync(fly) }
	}

	prepareMenuWindow(fly)
	if isContent {
		backdrop, err := captureContentBackdrop(fly, p.screenW, p.screenH)
		if err != nil {
			slog.Warn("capture popup backdrop", "err", err)
		} else {
			backdrop.ScreenW, backdrop.ScreenH = p.screenW, p.screenH
			p.backdrop = backdrop
			content.Backdrop = &p.backdrop
		}
	} else if image, err := captureWindowBackdrop(fly.NativeHandle()); err != nil {
		slog.Warn("capture popup backdrop", "err", err)
	} else if image != nil {
		if v, ok := view.(*desktopui.MenuView); ok {
			v.Backdrop.Image = image
		}
	}
	fly.OnClosed(func() {
		if stopper, ok := view.(interface{ Stop() }); ok {
			stopper.Stop()
		}
		p.stopClickWatcher()
		if p.flyout == fly {
			p.flyout = nil
			p.view = nil
			p.kind = PopupNone
		}
		if p.parent != nil {
			p.parent.Invalidate()
		}
	})
	fly.SetAlwaysOnTop(true)
	fly.Show()
	view.Begin()
	fly.Invalidate()
	p.startClickWatcher(fly)
	p.parent.Invalidate()
}

// Close 立即关闭当前弹层，用于退出、全屏等不能等待动画的场景。
func (p *PopupManager) Close() {
	if p == nil || p.flyout == nil {
		return
	}
	p.stopClickWatcher()
	fly := p.flyout
	p.flyout, p.view, p.kind = nil, nil, PopupNone
	fly.Close()
	if p.parent != nil {
		p.parent.Invalidate()
	}
}

func (p *PopupManager) closeAnimated() {
	if p.view == nil || p.flyout == nil {
		p.Close()
		return
	}
	p.view.RequestClose(nil)
	p.flyout.Invalidate()
}

func (p *PopupManager) startClickWatcher(fly *mygo.Window) {
	if fly == nil || fly.NativeHandle() == 0 {
		return
	}
	done := make(chan struct{})
	p.stopClickWatcher()
	p.watchDone = done
	go watchMenuClicks(fly.NativeHandle(), done, func() {
		mygo.RunOnMain(func() { p.closeFromOutside(fly) })
	})
}

func (p *PopupManager) stopClickWatcher() {
	if p.watchDone == nil {
		return
	}
	close(p.watchDone)
	p.watchDone = nil
}

func (p *PopupManager) closeFromOutside(fly *mygo.Window) {
	if p.flyout != fly {
		return
	}
	p.suppressToggle = time.Now().Add(300 * time.Millisecond)
	if p.view != nil {
		p.view.RequestClose(nil)
		fly.Invalidate()
		return
	}
	p.Close()
}

func (p *PopupManager) closeFlyoutAsync(fly *mygo.Window) {
	go func() {
		time.Sleep(10 * time.Millisecond)
		mygo.RunOnMain(func() {
			if p.flyout != fly {
				return
			}
			p.stopClickWatcher()
			p.flyout, p.view, p.kind = nil, nil, PopupNone
			fly.Close()
			if p.parent != nil {
				p.parent.Invalidate()
			}
		})
	}()
}
