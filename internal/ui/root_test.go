package desktopui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWallpaperBehindStatusBar 保证背景层不会盖住顶部状态栏，
// 否则主菜单及其中的退出入口将无法点击。状态栏改为玻璃后会采样壁纸颜色，
// 因此改为验证可交互性，不再依赖固定像素颜色。
func TestWallpaperBehindStatusBar(t *testing.T) {
	tt := ui.NewTester(Root, 240, 120)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("主菜单不可点击，可能被背景遮挡: %v", err)
	}
	menu := tt.Menu()
	if !slices.Contains(menu, "退出 Gesktop") {
		t.Fatalf("菜单项 %v 缺少退出入口", menu)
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
