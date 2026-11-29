package components

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSurfaceBuilds(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30))
		GlassSurface(c, PanelSpec(), func(c *ui.Context) {
			ui.Text(c, "glass surface")
			GlassOverlayButton(c, ButtonSpec(), "ok", nil)
		}).Size(300, 140)
	}, 640, 360)
	if !tt.HasText("glass surface") {
		t.Fatal("glass surface content missing")
	}
	if tt.Image() == nil {
		t.Fatal("tester produced no image")
	}
}

func TestOverlayButtonClick(t *testing.T) {
	clicked := 0
	tt := ui.NewTester(func(c *ui.Context) {
		GlassOverlayButton(c, ButtonSpec(), "tap", func() { clicked++ })
	}, 200, 100)
	if err := tt.Click("tap"); err != nil {
		t.Fatalf("click overlay button: %v", err)
	}
	if clicked != 1 {
		t.Fatalf("click count = %d, want 1", clicked)
	}
}

func TestOverlayMenuButton(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		GlassOverlayButtonBase(c, ButtonSpec()).Label("菜单").PopoverMenuButton(func(m *ui.Menu) {
			m.Item("退出")
		}, GlassMenuOptions(PanelSpec()))
	}, 320, 200)
	if err := tt.Click("菜单"); err != nil {
		t.Fatalf("click overlay menu button: %v", err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "退出") {
		t.Fatalf("menu = %v, want 退出", menu)
	}
}

// TestOverlayMenuButtonStyle 保证菜单项样式回调不会挡住点击或改变菜单内容。
func TestOverlayMenuButtonStyle(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		GlassOverlayButtonBase(c, ButtonSpec()).Label("菜单").PopoverMenuButton(func(m *ui.Menu) {
			m.Item("退出")
		}, GlassMenuOptions(PanelSpec(), func(item ui.Element) {
			item.FontWeight(500)
		}))
	}, 320, 200)
	if err := tt.Click("菜单"); err != nil {
		t.Fatalf("click overlay menu button: %v", err)
	}
	if menu := tt.Menu(); !slices.Contains(menu, "退出") {
		t.Fatalf("menu = %v, want 退出", menu)
	}
}

func TestGroupPaneLimit(t *testing.T) {
	panes := func(n int) []func(*ui.Context) {
		out := make([]func(*ui.Context), n)
		for i := range out {
			out[i] = func(c *ui.Context) { ui.Text(c, "pane") }
		}
		return out
	}

	t.Run("eight", func(t *testing.T) {
		ui.NewTester(func(c *ui.Context) {
			GlassGroup(c, ToolbarSpec(), panes(8)...)
		}, 640, 200)
	})

	t.Run("nine panics", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Fatal("expected panic above the eight-pane limit")
			}
		}()
		ui.NewTester(func(c *ui.Context) {
			GlassGroup(c, ToolbarSpec(), panes(9)...)
		}, 640, 200)
	})
}

func TestQualityFromEnvironment(t *testing.T) {
	if got := QualityAuto.effective(); got != QualityFull {
		t.Fatalf("auto quality = %v, want Full", got)
	}
	t.Setenv(qualityEnv, "lite")
	if got := QualityAuto.effective(); got != QualityLite {
		t.Fatalf("auto quality = %v, want Lite", got)
	}
	if got := QualityFull.effective(); got != QualityFull {
		t.Fatalf("explicit Full = %v", got)
	}
}

func TestPanelSpecEnforcesClarity(t *testing.T) {
	s := PanelSpec()
	s.Clarity = 0
	s = s.normalized()
	if s.Clarity != 0.5 {
		t.Fatalf("panel clarity = %v, want 0.5", s.Clarity)
	}
	s.MinClarity = 0
	s.Clarity = 0
	if got := s.normalized().Clarity; got != 0 {
		t.Fatalf("explicit override clarity = %v, want 0", got)
	}
}

func TestReduceTransparencyBuilds(t *testing.T) {
	tt := ui.NewTesterWith(func(c *ui.Context) {
		GlassSurface(c, PanelSpec(), func(c *ui.Context) {
			ui.Text(c, "opaque fallback")
		}).Size(200, 100)
	}, 640, 360, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceTransparency: true},
	})
	if tt.Image() == nil {
		t.Fatal("opaque fallback produced no image")
	}
}
