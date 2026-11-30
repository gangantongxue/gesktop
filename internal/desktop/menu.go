package desktop

import (
	"log/slog"
	"time"

	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// BarMenu 管理顶栏菜单 flyout。flyout 是独立顶层窗口，不受 32 DIP 顶栏裁剪。
type BarMenu struct {
	parent    *mygo.Window
	actions   desktopui.MenuActions
	flyout    *mygo.Window
	view      *desktopui.MenuView
	backdrop  desktopui.MenuBackdrop
	watchDone chan struct{}
	// suppressToggle 防止点击菜单外关闭时，同一次点击又被顶栏按钮重新打开。
	suppressToggle time.Time
}

func NewBarMenu(parent *mygo.Window, actions desktopui.MenuActions, screenW, screenH float32) *BarMenu {
	return &BarMenu{
		parent:  parent,
		actions: actions,
		backdrop: desktopui.MenuBackdrop{
			ScreenW: screenW,
			ScreenH: screenH,
		},
	}
}

// SetScreenSize 更新壁纸裁剪所需的整屏 DIP 尺寸。
func (m *BarMenu) SetScreenSize(width, height float32) {
	if m == nil {
		return
	}
	m.backdrop.ScreenW, m.backdrop.ScreenH = width, height
	if m.flyout != nil {
		m.flyout.Invalidate()
	}
}

// Toggle 在按钮下方打开或关闭菜单。调用方应在主线程执行。
func (m *BarMenu) Toggle(anchor ui.Rect) {
	if m == nil {
		return
	}
	// 点击菜单外已经触发关闭时，忽略同一次点击在顶栏按钮上产生的第二次开合。
	if m.flyout == nil && time.Now().Before(m.suppressToggle) {
		return
	}
	if m.flyout != nil {
		// 已打开时走吸入动画；没有 view（异常状态）则直接关闭。
		if m.view != nil {
			m.view.RequestClose(nil)
			m.flyout.Invalidate()
		} else {
			m.Close()
		}
		return
	}
	if m.parent == nil {
		return
	}

	// 顶栏是非激活窗口，先尝试把前台交给它，让 focusable flyout 能拿到键盘。
	focusForMenu(m.parent)

	var fly *mygo.Window
	view := &desktopui.MenuView{
		Actions:  m.actions,
		Backdrop: &m.backdrop,
		AnchorX:  anchor.W * 0.5,
		Position: func() (float32, float32) {
			if fly == nil {
				return 0, 0
			}
			x, y := fly.Position()
			return float32(x), float32(y)
		},
		OnClose: func() { m.closeFlyoutAsync(fly) },
	}

	fly = mygo.NewFlyout(mygo.FlyoutOptions{
		Parent: m.parent,
		Anchor: mygo.Rectangle{
			X: int(anchor.X), Y: int(anchor.Y),
			Width: int(anchor.W), Height: int(anchor.H),
		},
		Placement: mygo.PlacementBottomStart,
		Gap:       4,
		Width:     260,
		Height:    desktopui.MenuContentHeight(),
		Focusable: true,
		// 系统阴影会围绕整个 flyout 矩形画一条灰线；Genie 面板收缩时
		// 这条线仍留在窗口边缘，因此关闭系统阴影，只保留玻璃自身的 rim。
		Shadow:  false,
		Hidden:  true,
		Content: ui.View(view.Render),
	})
	m.flyout = fly
	m.view = view
	prepareMenuWindow(fly)
	// 在窗口显示前截取它背后的真实屏幕区域；菜单玻璃和动画占位都使用这张图。
	if backdrop, err := captureWindowBackdrop(fly.NativeHandle()); err != nil {
		slog.Warn("capture menu backdrop", "err", err)
	} else if backdrop != nil {
		view.Backdrop.Image = backdrop
	}
	fly.OnClosed(func() {
		m.stopClickWatcher()
		if m.flyout == fly {
			m.flyout = nil
			m.view = nil
		}
		m.parent.Invalidate()
	})
	// 顶栏是 topmost，菜单也必须 topmost 才能稳定盖在顶栏和视频上方。
	fly.SetAlwaysOnTop(true)
	fly.Show()
	view.Begin()
	fly.Invalidate()
	m.startClickWatcher(fly)
	m.parent.Invalidate()
}

// Close 立即关闭菜单，用于游戏进入、退出应用等不能等待动画的场景。
func (m *BarMenu) Close() {
	if m == nil || m.flyout == nil {
		return
	}
	m.stopClickWatcher()
	fly := m.flyout
	m.flyout = nil
	m.view = nil
	fly.Close()
	if m.parent != nil {
		m.parent.Invalidate()
	}
}

func (m *BarMenu) IsOpen() bool {
	return m != nil && m.flyout != nil
}

func (m *BarMenu) startClickWatcher(fly *mygo.Window) {
	if m == nil || fly == nil {
		return
	}
	hwnd := fly.NativeHandle()
	if hwnd == 0 {
		return
	}
	done := make(chan struct{})
	m.stopClickWatcher()
	m.watchDone = done
	go watchMenuClicks(hwnd, done, func() {
		mygo.RunOnMain(func() { m.closeFromOutside(fly) })
	})
}

func (m *BarMenu) stopClickWatcher() {
	if m == nil || m.watchDone == nil {
		return
	}
	close(m.watchDone)
	m.watchDone = nil
}

func (m *BarMenu) closeFromOutside(fly *mygo.Window) {
	if m == nil || m.flyout != fly {
		return
	}
	// 同一次鼠标抬起可能落到顶栏按钮上；给 Toggle 一个短暂抑制窗口。
	m.suppressToggle = time.Now().Add(300 * time.Millisecond)
	if m.view != nil {
		m.view.RequestClose(nil)
		fly.Invalidate()
		return
	}
	m.Close()
}

// closeFlyoutAsync 在吸入动画结束后的下一帧真正销毁窗口。
func (m *BarMenu) closeFlyoutAsync(fly *mygo.Window) {
	go func() {
		time.Sleep(10 * time.Millisecond)
		mygo.RunOnMain(func() {
			if m.flyout != fly {
				return
			}
			m.stopClickWatcher()
			m.flyout = nil
			m.view = nil
			fly.Close()
			if m.parent != nil {
				m.parent.Invalidate()
			}
		})
	}()
}
