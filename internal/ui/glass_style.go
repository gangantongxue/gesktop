package desktopui

import (
	"gesktop/internal/ui/components"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// barGlassSpec 返回顶栏与底部 Dock 共用的同一份液态玻璃参数。
// 两处材质必须完全一致，唯一的差异是圆角：顶栏用 10，Dock 用自己的圆角。
func barGlassSpec(radius float32) components.Spec {
	spec := components.ToolbarSpec()
	spec.Style = glass.Clear
	spec.Tint = ui.RGBA(255, 255, 255, 0.3)
	spec.Radius = radius
	spec.Padding = 0
	spec.Gap = 0
	spec.Merge = 0
	return spec
}
