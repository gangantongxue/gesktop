package desktopui

import (
	_ "embed"
	"log/slog"
	"sync"

	"github.com/egoist/mygo/ui"
)

// fontFamily 让拉丁字符使用 JetBrains Mono，中文回退到等宽的 Sarasa Mono SC。
// 两者都是等宽字体，中文不会再回退到系统里的非等宽字体。
const fontFamily = "JetBrains Mono, Sarasa Mono SC"

//go:embed assets/fonts/JetBrainsMono-Regular.ttf
var jetBrainsMonoRegular []byte

//go:embed assets/fonts/JetBrainsMono-Medium.ttf
var jetBrainsMonoMedium []byte

//go:embed assets/fonts/SarasaMonoSC-SemiBold.ttf
var sarasaMonoSCSemiBold []byte

// registerFonts 把随应用打包的字体注册到 mygo；重复注册会向同名 family 叠加字面，
// 所以只做一次。字体随应用分发，不依赖用户机器是否安装。
var registerFonts = sync.OnceFunc(func() {
	for _, f := range []struct {
		name   string
		data   []byte
		family string
	}{
		{"JetBrains Mono Regular", jetBrainsMonoRegular, "JetBrains Mono"},
		{"JetBrains Mono Medium", jetBrainsMonoMedium, "JetBrains Mono"},
		// 中文只注册 SemiBold：mygo 的字体回退不按字重细挑，
		// 若同时注册 Regular，中文会落到常规字面，看起来偏细。
		{"Sarasa Mono SC SemiBold", sarasaMonoSCSemiBold, "Sarasa Mono SC"},
	} {
		if err := ui.RegisterFont(f.data, f.family); err != nil {
			slog.Error("register app font", "font", f.name, "err", err)
		}
	}
})

// applyFont 给整个应用设置字体，同时保留系统深浅色和桌面偏好的跟随。
// view 每次构建都会走这里，所以系统主题变化后字体仍然生效。
func applyFont(c *ui.Context) {
	registerFonts()
	t := *c.Theme()
	t.Font = fontFamily
	c.SetTheme(t.WithPreferences(c.Preferences()))
}
