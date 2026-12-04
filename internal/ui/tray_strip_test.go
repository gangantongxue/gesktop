package desktopui

import (
	"testing"

	"gesktop/internal/topbar"
	"gesktop/internal/tray"
)

// 顶栏只直接显示 Pinned 或 Windows 常驻项；Hidden 能把常驻项压回扩展层，
// Off 则两处都不出现。
func TestTrayListsSplitsDirectAndOverflow(t *testing.T) {
	v := &BarView{
		Config: topbar.Config{Tray: topbar.TrayConfig{
			Enabled: true,
			Pinned:  []string{"*clash*"},
			Hidden:  []string{"onedrive.exe"},
			Off:     []string{"offscreen.exe"},
		}},
		TrayItems: []tray.Item{
			{ID: "clash", Exe: "clash-verge.exe", Tooltip: "Clash Verge"},
			{ID: "onedrive", Exe: "onedrive.exe", Promoted: true},
			{ID: "steam", Exe: "steam.exe"},
			{ID: "off", Exe: "offscreen.exe"},
		},
	}
	direct, overflow := v.trayLists(7)
	if len(direct) != 1 || direct[0].ID != "clash" {
		t.Fatalf("direct = %v, want [clash]", ids(direct))
	}
	if len(overflow) != 2 || overflow[0].ID != "onedrive" || overflow[1].ID != "steam" {
		t.Fatalf("overflow = %v, want [onedrive steam]", ids(overflow))
	}
}

// Windows 常驻项默认直接显示。数量超过顶栏位置时要留一个位置给下箭头，
// 放不下的常驻项和其余图标一起进扩展层。
func TestTrayListsReservesArrowSlot(t *testing.T) {
	v := &BarView{
		Config: topbar.Config{Tray: topbar.TrayConfig{
			Enabled: true,
			Pinned:  []string{"a.exe", "b.exe", "c.exe"},
		}},
		TrayItems: []tray.Item{
			{ID: "a", Exe: "a.exe"},
			{ID: "b", Exe: "b.exe"},
			{ID: "c", Exe: "c.exe"},
			{ID: "d", Exe: "d.exe"},
		},
	}
	direct, overflow := v.trayLists(3)
	if len(direct) != 2 || direct[0].ID != "a" || direct[1].ID != "b" {
		t.Fatalf("direct = %v, want [a b]", ids(direct))
	}
	if len(overflow) != 2 || overflow[0].ID != "c" || overflow[1].ID != "d" {
		t.Fatalf("overflow = %v, want [c d]", ids(overflow))
	}
}

func ids(items []tray.Item) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}
