package desktopui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestApplyFont 验证全局字体生效，且没有破坏系统深浅色的跟随。
func TestApplyFont(t *testing.T) {
	for _, dark := range []bool{false, true} {
		var (
			gotFont string
			gotDark bool
		)
		ui.NewTesterWith(func(c *ui.Context) {
			applyFont(c)
			gotFont = c.Theme().Font
			gotDark = c.Theme().Dark
		}, 320, 200, ui.TesterOptions{Dark: dark})

		if gotFont != fontFamily {
			t.Errorf("dark=%v: theme font = %q, want %q", dark, gotFont, fontFamily)
		}
		if gotDark != dark {
			t.Errorf("dark=%v: theme dark = %v, want %v", dark, gotDark, dark)
		}
	}
}

// TestFontsRegistered 验证两套随应用分发的字体都已注册，未安装的机器也能使用。
func TestFontsRegistered(t *testing.T) {
	registerFonts()
	want := map[string]bool{
		"JetBrains Mono": false,
		"Sarasa Mono SC": false,
	}
	for _, f := range ui.FontFamilies() {
		if _, ok := want[f.Name]; !ok {
			continue
		}
		if !f.Registered {
			t.Errorf("font %q is not registered", f.Name)
		}
		want[f.Name] = true
	}
	for name, ok := range want {
		if !ok {
			t.Errorf("font family %q missing from FontFamilies", name)
		}
	}
}
