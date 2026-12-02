package desktopui

import (
	"testing"
	"time"

	"gesktop/internal/sysinfo"

	"github.com/egoist/mygo/ui"
)

// TestBarMenuButton 保证顶栏菜单按钮可点击，并能把按钮位置交给 flyout 控制器。
func TestBarMenuButton(t *testing.T) {
	var anchor ui.Rect
	view := func(c *ui.Context) {
		v := &BarView{
			ScreenW: 240,
			ScreenH: 120,
			OnMenu:  func(r ui.Rect) { anchor = r },
		}
		v.Render(c)
	}
	tt := ui.NewTester(view, 240, 40)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("主菜单不可点击: %v", err)
	}
	if anchor.W <= 0 || anchor.H <= 0 {
		t.Fatalf("menu anchor = %+v, want non-empty bounds", anchor)
	}
}

// TestBarBatteryPercent 保证电池图标旁常显精确电量，不依赖会被 32 DIP 窗口裁掉的 tooltip。
func TestBarBatteryPercent(t *testing.T) {
	view := func(c *ui.Context) {
		v := &BarView{
			ScreenW: 320,
			ScreenH: 40,
			Snapshot: func() sysinfo.Snapshot {
				return sysinfo.Snapshot{HasBattery: true, Battery: 87}
			},
		}
		v.Render(c)
	}
	tt := ui.NewTester(view, 320, 40)
	if _, ok := tt.Find("87%"); !ok {
		t.Fatalf("电池百分比没有显示；texts = %q", tt.Texts())
	}
}

func TestMenuItems(t *testing.T) {
	var refreshed, closed bool
	view := &MenuView{
		Actions: MenuActions{
			RefreshWallpaper: func() { refreshed = true },
		},
		Backdrop: &MenuBackdrop{ScreenW: 260, ScreenH: float32(MenuContentHeight())},
		OnClose:  func() { closed = true },
	}
	tt := ui.NewTester(view.Render, 260, MenuContentHeight())
	view.Begin()
	tt.Frame()
	if err := tt.Click("刷新背景"); err != nil {
		t.Fatalf("刷新背景不可点击: %v", err)
	}
	if !refreshed {
		t.Fatal("刷新背景没有调用动作")
	}
	tt.Advance(500 * time.Millisecond)
	if !closed {
		t.Fatal("刷新背景后没有在吸入动画结束时关闭菜单")
	}
}

func (v *MenuView) Progress() float32 {
	if v == nil || v.genie == nil {
		return 0
	}
	return v.genie.Progress()
}

func TestMenuOpenAnimation(t *testing.T) {
	view := &MenuView{
		Backdrop: &MenuBackdrop{ScreenW: 260, ScreenH: float32(MenuContentHeight())},
	}
	tt := ui.NewTester(view.Render, 260, MenuContentHeight())
	view.Begin()
	tt.Frame()
	t.Logf("after first frame progress=%v", view.Progress())
	tt.Advance(130 * time.Millisecond)
	mid := view.Progress()
	t.Logf("after 130ms progress=%v", mid)
	if mid <= 0.01 || mid >= 0.99 {
		t.Fatalf("mid-animation progress = %v, want between 0 and 1", mid)
	}
	tt.Advance(300 * time.Millisecond)
	if got := view.Progress(); got > 0.01 {
		t.Fatalf("after animation progress = %v, want 0", got)
	}
}

func TestMenuSVGs(t *testing.T) {
	tests := []struct {
		name string
		data []byte
	}{
		{name: "black", data: menuBlackSVG},
		{name: "white", data: menuWhiteSVG},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ui.ParseSVG(tt.data); err != nil {
				t.Fatalf("解析 %s 菜单图标失败: %v", tt.name, err)
			}
		})
	}
}
