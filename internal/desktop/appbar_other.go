//go:build !windows

package desktop

import (
	"fmt"

	"github.com/egoist/mygo"
)

// AppBarCallbacks 在非 Windows 平台保留同样的接口形状。
type AppBarCallbacks struct {
	OnHide          func()
	OnScreenChanged func(Monitor)
	OnShown         func(Rect)
	OnFullscreen    func()
	OnHotkey        func()
}

// BarAppBar 在非 Windows 平台只负责显示/隐藏普通顶栏窗口。
type BarAppBar struct {
	win     *mygo.Window
	cb      AppBarCallbacks
	visible bool
}

func NewBarAppBar(win *mygo.Window, cb AppBarCallbacks) *BarAppBar {
	return &BarAppBar{win: win, cb: cb}
}

func (a *BarAppBar) Start() error {
	if a == nil || a.win == nil {
		return fmt.Errorf("nil bar window")
	}
	if a.cb.OnScreenChanged != nil {
		if mon, err := PrimaryMonitor(); err == nil {
			a.cb.OnScreenChanged(mon)
		}
	}
	a.win.ShowInactive()
	a.visible = true
	return nil
}

func (a *BarAppBar) Stop() {
	if a == nil {
		return
	}
	if a.cb.OnHide != nil {
		a.cb.OnHide()
	}
	a.visible = false
}

func (a *BarAppBar) Hide() {
	if a == nil || !a.visible {
		return
	}
	if a.cb.OnHide != nil {
		a.cb.OnHide()
	}
	a.win.Hide()
	a.visible = false
}

func (a *BarAppBar) Show() error {
	if a == nil || a.win == nil {
		return fmt.Errorf("nil bar window")
	}
	if a.cb.OnScreenChanged != nil {
		if mon, err := PrimaryMonitor(); err == nil {
			a.cb.OnScreenChanged(mon)
		}
	}
	a.win.ShowInactive()
	a.visible = true
	return nil
}

func (a *BarAppBar) Visible() bool {
	return a != nil && a.visible
}
