package desktopui

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestWallpaperBehindStatusBar 保证背景层不会盖住顶部状态栏，
// 否则主菜单及其中的退出入口将无法点击。
func TestWallpaperBehindStatusBar(t *testing.T) {
	tt := ui.NewTester(Root, 240, 120)
	tt.Frame()
	got := tt.Image().RGBAAt(4, 4)
	if got == (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("状态栏被白色背景覆盖: %v", got)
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
