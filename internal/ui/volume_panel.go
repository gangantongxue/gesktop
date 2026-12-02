package desktopui

import (
	"gesktop/internal/sysinfo"

	"github.com/egoist/mygo/ui"
)

// BuildVolumePanel 返回音量弹层的内容构建函数：
// 整块瓦片与快捷设置内的音量部分一致，右侧 > 打开声音设置。
func BuildVolumePanel(snapshot func() sysinfo.Snapshot) func(*ui.Context) {
	state := &volumeState{}
	return func(c *ui.Context) {
		panelRoot(c, func() {
			volumeTile(c, snapshot(), state)
		})
	}
}
