package tray

import "testing"

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, name string
		want          bool
	}{
		{"steam.exe", "steam.exe", true},
		{"Steam.exe", "steam.exe", true},
		{"steam.exe", "steamwebhelper.exe", false},
		{"", "steam.exe", false},
		{"*Updater*.exe", "AdobeUpdater.exe", true},
		{"*Updater*.exe", "updater.exe", true},
		{"*Updater*.exe", "Steam.exe", false},
		{"*.exe", "anything.exe", true},
		{"C:\\APPs\\Steam\\steam.exe", "C:\\APPs\\Steam\\steam.exe", true},
		{"C:\\APPs\\Steam\\steam.exe", "C:\\Other\\steam.exe", false},
		// 中间的段按顺序消费，剩下的必须以结尾段收口。
		{"a*b*c", "abc", true},
		{"a*b*c", "axcbxc", true},
		{"a*b*c", "ab", false},
	}
	for _, c := range cases {
		if got := Match(c.pattern, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}

func TestMatchAny(t *testing.T) {
	it := Item{Path: `C:\APPs\Steam\steam.exe`, Exe: "steam.exe"}
	if !it.MatchAny([]string{"Dropbox.exe", "steam.exe"}) {
		t.Error("expected exe name to match")
	}
	if !it.MatchAny([]string{"*Updater*.exe", `C:\APPs\*\steam.exe`}) {
		t.Error("expected path glob to match")
	}
	if it.MatchAny([]string{"OneDrive.exe"}) {
		t.Error("expected no match")
	}
	// 空模式不能匹配任何东西，否则一条空配置就把全部图标关掉了。
	if it.MatchAny([]string{""}) {
		t.Error("empty pattern must not match")
	}
}

func TestLabel(t *testing.T) {
	if got := (Item{Tooltip: " Steam 正在同步 ", Exe: "steam.exe"}).Label(); got != "Steam 正在同步" {
		t.Errorf("Label() = %q, want trimmed tooltip", got)
	}
	if got := (Item{Exe: "feishu.exe"}).Label(); got != "feishu.exe" {
		t.Errorf("Label() = %q, want exe name", got)
	}
}

// 同名图标只保留一个，Windows 常驻项优先；空白提示按 exe 合并。
func TestDedupe(t *testing.T) {
	items := []Item{
		{ID: "a", Exe: "nvcontainer.exe", Tooltip: "NVIDIA 设置"},
		{ID: "b", Exe: "nvdisplay.container.exe", Tooltip: "NVIDIA 设置"},
		{ID: "c", Exe: "explorer.exe"},
		{ID: "d", Exe: "explorer.exe"},
		{ID: "e", Exe: "steam.exe"},
		{ID: "f", Exe: "steam.exe", Promoted: true},
	}
	got := dedupe(items)
	if len(got) != 3 {
		t.Fatalf("dedupe kept %d items, want 3: %+v", len(got), got)
	}
	if got[0].ID != "a" || got[1].ID != "c" || got[2].ID != "f" {
		t.Errorf("dedupe = %s/%s/%s, want a/c/f", got[0].ID, got[1].ID, got[2].ID)
	}
}
