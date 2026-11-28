package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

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
