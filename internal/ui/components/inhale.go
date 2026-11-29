package components

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// InhaleSpec 描述「吸入」动画的几何与时长。坐标按元素自身理解：
// Scale 是收缩到的比例，X/Y 是收缩时朝触发点移动的 DIP，
// OriginX/OriginY 是 TransformOrigin 在元素上的比例位置。
type InhaleSpec struct {
	Duration         time.Duration
	Scale            float32
	X, Y             float32
	OriginX, OriginY float32
}

// DefaultInhaleSpec 是菜单面板的默认参数：向左上方的触发按钮收缩。
func DefaultInhaleSpec() InhaleSpec {
	return InhaleSpec{
		Duration: 150 * time.Millisecond,
		Scale:    0.2,
		Y:        -12,
	}
}

// normalized 补全零值并把比例限制在合理范围。负时长保留，用于显式关闭动画。
func (s InhaleSpec) normalized() InhaleSpec {
	if s.Duration == 0 {
		s.Duration = 150 * time.Millisecond
	}
	if s.Scale <= 0 || s.Scale >= 1 {
		s.Scale = 0.2
	}
	s.OriginX = min(max(s.OriginX, 0), 1)
	s.OriginY = min(max(s.OriginY, 0), 1)
	return s
}

// Transition 返回配套的 Enter/Exit 配置。两段共用同一组空间参数，
// 入场用 EaseOut，退场用 EaseIn：EaseOut(t) = 1 - EaseIn(1-t)，
// 因此入场正好是吸入过程的倒放。只启用 Position 通道，缩放走 transform、
// 淡出走 opacity，避免逐帧改布局、颜色或玻璃材质。
func (s InhaleSpec) Transition() ui.ElementTransition {
	s = s.normalized()
	enter := &ui.Motion{X: s.X, Y: s.Y, Scale: s.Scale, Opacity: 0, Flip: true}
	exit := &ui.Motion{X: s.X, Y: s.Y, Scale: s.Scale, Opacity: 0, Flip: true}
	return ui.ElementTransition{
		Duration:     s.Duration,
		Ease:         ui.EaseOut,
		ExitDuration: s.Duration,
		ExitEase:     ui.EaseIn,
		Position:     true,
		Enter:        enter,
		Exit:         exit,
	}
}

// Inhale 给任意元素挂上吸入退场和倒放入场。元素需要在跨帧之间保持
// 稳定身份（例如 mygo 菜单面板已有 Key）；退场副本不接指针和焦点。
func Inhale(e ui.Element, s InhaleSpec) {
	s = s.normalized()
	e.TransformOrigin(s.OriginX, s.OriginY).Transition(s.Transition())
}
