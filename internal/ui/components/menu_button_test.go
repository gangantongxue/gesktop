package components

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func testMenuIcon() *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24"><rect width="24" height="24"/></svg>`))
}

func TestGlassIconMenuButton(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		menu := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButton(c, menu, PanelSpec(), func(m *ui.Menu) {
			m.Item("刷新背景")
		}, func(item ui.Element) {
			item.FontWeight(500)
		})
	}, 320, 200)

	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("click glass icon menu button: %v", err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "刷新背景") {
		t.Fatalf("menu = %v, want 刷新背景", menu)
	}
}
