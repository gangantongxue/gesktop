package desktopui

import (
	"gesktop/internal/sysinfo"
	"gesktop/internal/system"

	"github.com/egoist/mygo/ui"
)

// BuildVolumePanel 返回音量弹层的内容构建函数。
func BuildVolumePanel(snapshot func() sysinfo.Snapshot) func(*ui.Context) {
	state := &volumeState{}
	return func(c *ui.Context) {
		t := c.Theme()
		snap := snapshot()
		ui.Column(c).Fill().Padding(14).Gap(10).Children(func() {
			ui.Text(c, "音量").FontSize(14).FontWeight(600).TextColor(t.Text)
			volumeControl(c, snap, state)
			ui.Divider(c).TextColor(t.Border)
			actionButton(c, "设置", func() { _ = system.OpenSettings("sound") })
		})
	}
}
