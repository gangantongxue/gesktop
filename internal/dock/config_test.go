package dock

import "testing"

// Layout 与 WindowWidth 必须对得上：最后一个图标的右边缘加上右内边距
// 正好等于窗口宽度，否则图标会贴边或者右侧留白不一致。
func TestLayoutMatchesWindowWidth(t *testing.T) {
	cases := []struct{ pinned, running int }{
		{0, 0},
		{1, 0},
		{0, 1},
		{2, 3},
		{5, 1},
	}
	for _, c := range cases {
		centers := Layout(c.pinned, c.running)
		want := c.pinned + c.running + 1 // 回收站始终在
		if len(centers) != want {
			t.Fatalf("Layout(%d, %d) returned %d centers, want %d", c.pinned, c.running, len(centers), want)
		}
		// 反推最后一个图标的左边缘：中心减半宽。
		lastLeft := centers[len(centers)-1] - IconSizeDIP/2
		got := lastLeft + IconSizeDIP + PaddingXDIP
		if got != WindowWidth(c.pinned, c.running) {
			t.Errorf("Layout(%d, %d) last icon right edge + padding = %v, WindowWidth = %v",
				c.pinned, c.running, got, WindowWidth(c.pinned, c.running))
		}
	}
}

// 分割线只占位不占下标：它两侧的图标在 Layout 里的序号要和视图一致。
func TestLayoutDividerDoesNotShiftIcons(t *testing.T) {
	withDivider := Layout(2, 2)
	// 第三个中心是第一个运行区图标；它左边应是分割线加两个间距。
	pinnedRight := withDivider[1] + IconSizeDIP/2
	gap := float32(GapDIP*2 + DividerWidthDIP)
	runningLeft := withDivider[2] - IconSizeDIP/2
	if runningLeft-pinnedRight != gap {
		t.Errorf("gap across divider = %v, want %v", runningLeft-pinnedRight, gap)
	}
}

// 单侧为空也保留分割线，它同时是跨区拖拽的投放点。
func TestLayoutKeepsDividerOnOneSection(t *testing.T) {
	pinnedOnly := Layout(1, 0)
	if got, want := pinnedOnly[0], float32(PaddingXDIP)+IconSizeDIP/2; got != want {
		t.Errorf("pinned center = %v, want %v", got, want)
	}
	runningOnly := Layout(0, 1)
	want := float32(PaddingXDIP+DividerWidthDIP+GapDIP) + IconSizeDIP/2
	if got := runningOnly[0]; got != want {
		t.Errorf("running center = %v, want %v (divider before the first icon)", got, want)
	}
	if WindowWidth(1, 0) != WindowWidth(0, 1) {
		t.Errorf("single-section widths differ: %v vs %v", WindowWidth(1, 0), WindowWidth(0, 1))
	}
}

func TestNormalizeDropsDuplicates(t *testing.T) {
	cfg := Normalize(Config{
		Version: 99,
		Pinned: []PinnedApp{
			{Path: `C:\a\app.exe`, Name: "A"},
			{Path: `C:\a\APP.EXE`, Name: "dup"},
			{AUMID: "Packaged!App", Name: "U"},
			{Name: "no path"},
		},
		Order: []string{"path:c:\\a\\app.exe", "PATH:C:\\A\\APP.EXE", ""},
	})
	if cfg.Version != ConfigVersion {
		t.Errorf("Version = %d, want %d", cfg.Version, ConfigVersion)
	}
	if len(cfg.Pinned) != 2 {
		t.Fatalf("Pinned = %d entries, want 2 (path duplicate and empty dropped)", len(cfg.Pinned))
	}
	if len(cfg.Order) != 1 {
		t.Fatalf("Order = %d entries, want 1", len(cfg.Order))
	}
}

func TestMoveRunningInsertsWhenAbsent(t *testing.T) {
	cfg := Normalize(Config{Order: []string{"a", "b"}})
	// 从常驻区拖过来的图标不在 Order 里，应该被插入而不是被丢掉。
	if !cfg.MoveRunning("c", "b") {
		t.Fatal("MoveRunning should insert a missing id")
	}
	want := []string{"a", "c", "b"}
	if len(cfg.Order) != len(want) {
		t.Fatalf("Order = %v, want %v", cfg.Order, want)
	}
	for i := range want {
		if cfg.Order[i] != want[i] {
			t.Fatalf("Order = %v, want %v", cfg.Order, want)
		}
	}
	// 移到自己已经在的位置：a 会被挪到 b 前面（也就是 c 之后），
	// 这是重排不是 no-op，只验证结果稳定即可。
	if !cfg.MoveRunning("a", "b") {
		t.Fatal("MoveRunning should reorder a before b")
	}
	if cfg.Order[0] != "c" || cfg.Order[1] != "a" || cfg.Order[2] != "b" {
		t.Errorf("Order = %v, want [c a b]", cfg.Order)
	}
}

func TestMovePinnedCrossSection(t *testing.T) {
	cfg := Normalize(Config{Pinned: []PinnedApp{{Path: `C:\a.exe`}, {Path: `C:\b.exe`}}})
	if !cfg.MovePinned("path:c:\\b.exe", "path:c:\\a.exe") {
		t.Fatal("MovePinned should reorder")
	}
	if cfg.Pinned[0].Path != `C:\b.exe` {
		t.Errorf("Pinned[0].Path = %q, want C:\\b.exe", cfg.Pinned[0].Path)
	}
}
