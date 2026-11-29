// Package components 提供可复用的 Native UI 组件。
//
// 液态玻璃部分把 mygo 的 plugins/glass 收成项目级组件，并把苹果的规则编码进 API：
// 玻璃只作为顶层表面，表面内部用薄覆盖层按钮；相邻控件用 Group 合并采样；
// 展开动画只变形一个玻璃元素，不叠加第二层玻璃。
// 使用规范、API 速查与性能上限见本包 README.md。
package components

import (
	"os"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// maxGroupPanes 与 mygo glass.Group 的着色器上限一致：超过 8 个 pane 不会渲染。
const maxGroupPanes = 8

// Quality 决定玻璃是否产生 backdrop effect。
type Quality uint8

const (
	// QualityAuto 从 GESTKOP_GLASS_QUALITY 读取档位，未设置时等价于 Full。
	QualityAuto Quality = iota
	// QualityFull 使用 shader 玻璃，产生 backdrop 捕获与模糊。
	QualityFull
	// QualityLite 只画半透明填充和描边，完全不产生 backdrop effect。
	QualityLite
)

// qualityEnv 是自动档位的环境变量；"lite" 选择低占用档，其余值选择 Full。
const qualityEnv = "GESTKOP_GLASS_QUALITY"

// effective 解析自动档位。每次读取环境变量，便于测试与运行时切换。
func (q Quality) effective() Quality {
	switch q {
	case QualityFull, QualityLite:
		return q
	default:
		if os.Getenv(qualityEnv) == "lite" {
			return QualityLite
		}
		return QualityFull
	}
}

// Spec 是一组玻璃外观参数。集中在这里，方便一处调参、多个组件复用。
type Spec struct {
	Quality     Quality
	Style       glass.Style
	Tint        ui.Color
	Clarity     float32
	MinClarity  float32
	Radius      float32
	Padding     float32
	Gap         float32
	Merge       float32
	Interactive bool
}

// normalized 补全零值并把 Clarity 限制在 [MinClarity, 1]。
// MinClarity 是面板必须保持的最低通透度；调成 0 可以显式覆盖预设。
func (s Spec) normalized() Spec {
	s.Clarity = min(max(s.Clarity, s.MinClarity), 1)
	if s.Radius <= 0 {
		s.Radius = 14
	}
	s.Padding = max(s.Padding, 0)
	s.Gap = max(s.Gap, 0)
	s.Merge = max(s.Merge, 0)
	return s
}

// glass 把 Spec 转成 mygo 的玻璃材质。Native 始终为 false：
// 本项目没有 WebView，且窗口不透明，Native 路径只会带来额外合成开销。
func (s Spec) glass() glass.Glass {
	return glass.Glass{
		Style:   s.Style,
		Tint:    s.Tint,
		Clarity: s.Clarity,
	}
}

// PanelSpec 是大面板预设。大面板强制 Clarity 0.5，模糊半径减半，成本更低。
func PanelSpec() Spec {
	return Spec{
		Clarity:    0.5,
		MinClarity: 0.5,
		Radius:     22,
		Padding:    16,
	}
}

// ToolbarSpec 是工具栏预设，多个 pane 通过 Merge 合成一张表面。
func ToolbarSpec() Spec {
	return Spec{
		Clarity: 0.5,
		Radius:  18,
		Padding: 8,
		Gap:     6,
		Merge:   24,
	}
}

// ChipSpec 是小标签预设，带按压放大反馈。
func ChipSpec() Spec {
	return Spec{Radius: 14, Padding: 6, Gap: 6, Interactive: true}
}

// ButtonSpec 是玻璃按钮预设。小控件的模糊半径约 1 DIP，保持默认 Clarity 即可。
func ButtonSpec() Spec {
	return Spec{Radius: 14, Padding: 8, Interactive: true}
}

// LensSpec 是游动透镜预设。Clear 材质几乎不模糊，适合叠在彩色背景上做动画。
func LensSpec() Spec {
	return Spec{Style: glass.Clear, Radius: 28, Padding: 8, Interactive: true}
}

// surfaceMaterial 同时承载 Full 的 shader 玻璃与 Lite 的普通填充。
type surfaceMaterial struct {
	Spec Spec
}

// BuildMaterial 实现 ui.MaterialBuilder：交互反馈在材质里用 Animate 驱动，
// 每一帧由 mygo 重建材质，不会在组件内部持有动画状态。
func (m surfaceMaterial) BuildMaterial(e ui.Element) ui.Material {
	s := m.Spec.normalized()
	if s.Quality.effective() == QualityLite {
		if !s.Interactive {
			return m
		}
		target := float32(0)
		if e.Pressed() {
			target = 1
		}
		return liteInteractive{base: m, press: e.Animate(litePressKey{}, target, 150*time.Millisecond)}
	}
	if !s.Interactive {
		return m
	}
	return fullInteractive{base: m, material: s.glass().BuildMaterial(e)}
}

// PaintMaterial 按档位绘制玻璃或普通填充。
func (m surfaceMaterial) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	s := m.Spec.normalized()
	if s.Quality.effective() == QualityLite {
		paintLite(p, box, radii, s, 0)
		return
	}
	s.glass().PaintMaterial(p, box, radii)
}

// fullInteractive 把 mygo 内置的交互动画透明地接回来。
type fullInteractive struct {
	base     surfaceMaterial
	material ui.Material
}

func (m fullInteractive) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	m.material.PaintMaterial(p, box, radii)
}

// liteInteractive 是 Lite 档下的按压反馈：只改变填充透明度，不请求 backdrop。
type liteInteractive struct {
	base  surfaceMaterial
	press float32
}

func (m liteInteractive) PaintMaterial(p *ui.Painter, box ui.Rect, radii [4]float32) {
	paintLite(p, box, radii, m.base.Spec.normalized(), m.press)
}

// litePressKey 与 mygo glass 内部的按键区分开，避免两处动画互相覆盖。
type litePressKey struct{}

// paintLite 画低占用替代材质：主题表面色 + 低透明描边，零 backdrop pass。
func paintLite(p *ui.Painter, box ui.Rect, radii [4]float32, s Spec, press float32) {
	t := p.Theme()
	c := t.Surface
	if s.Style == glass.Clear {
		c = t.Background
	}
	if s.Tint.A > 0 {
		c = c.Mix(s.Tint, min(float32(s.Tint.A)/255*(0.7+0.2*press), 1))
	}
	edge := ui.RGBA(0, 0, 0, 0.08)
	if t.Dark {
		edge = ui.RGBA(255, 255, 255, min(0.12+0.08*press, 1))
	}
	if radii[0] == radii[1] && radii[0] == radii[2] && radii[0] == radii[3] {
		p.FillRadii(box, radii, c)
		p.Stroke(box, edge, radii[0], 1)
		return
	}
	// mygo 的 Stroke 只接受统一半径。上下圆角不一致时用两层矩形描边，
	// 让状态栏上边的直角在 Lite 档也不会被画成圆角。
	const w = float32(1)
	if box.W <= 2*w || box.H <= 2*w {
		p.FillRadii(box, radii, c)
		return
	}
	inner := ui.Rect{X: box.X + w, Y: box.Y + w, W: box.W - 2*w, H: box.H - 2*w}
	var innerRadii [4]float32
	for i, r := range radii {
		innerRadii[i] = max(r-w, 0)
	}
	p.FillRadii(box, radii, edge)
	p.FillRadii(inner, innerRadii, c)
}

// GlassSurface 创建一块玻璃面板。build 里只放普通内容或 GlassOverlayButton；
// 不要再把 GlassSurface 放进 build，玻璃叠玻璃既不符合苹果规范也更贵。
func GlassSurface(c *ui.Context, spec Spec, build func(*ui.Context)) ui.Element {
	s := spec.normalized()
	e := ui.Box(c).Radius(s.Radius).Padding(s.Padding).Material(surfaceMaterial{Spec: s})
	if build != nil {
		e.Children(func() { build(c) })
	}
	return e
}

// GlassOverlayButtonBase 创建玻璃表面上的薄覆盖按钮基底：普通填充、细描边与悬停反馈。
// 它不绑定 label 或点击行为，由调用方继续添加图标、弹出菜单等。
func GlassOverlayButtonBase(c *ui.Context, spec Spec) ui.Element {
	s := spec.normalized()
	b := ui.ButtonBase(c).Radius(s.Radius).Padding(s.Padding)
	fill, border := ui.RGBA(0, 0, 0, 0.05), ui.RGBA(0, 0, 0, 0.10)
	if c.Theme().Dark {
		fill, border = ui.RGBA(255, 255, 255, 0.10), ui.RGBA(255, 255, 255, 0.18)
	}
	b.Background(fill).BorderWidth(1).BorderColor(border)
	if s.Interactive && b.Hovered() {
		b.Background(fill.Mix(border, 0.35))
	}
	return b
}

// GlassOverlayButton 是放在玻璃表面的按钮：普通填充、细描边、按压反馈，
// 对应苹果建议的 fills / transparency / vibrancy，而不是第二层玻璃。
func GlassOverlayButton(c *ui.Context, spec Spec, label string, onClick func()) ui.Element {
	b := GlassOverlayButtonBase(c, spec).Label(label)
	if onClick != nil {
		b.OnClick(onClick)
	}
	return b
}

// GlassMenuOptions 让自绘弹出菜单的面板使用玻璃材质。菜单项保持主题默认高亮，
// 不在玻璃上再叠第二层玻璃；玻璃材质自带描边，所以去掉主题边框避免双重描边。
// style 非空时在主题画完菜单行后调用，可调整字重等文字样式，不影响原有高亮。
func GlassMenuOptions(spec Spec, style ...func(ui.Element)) ui.PopoverMenuButtonOptions {
	s := spec.normalized()
	opts := ui.PopoverMenuButtonOptions{
		Panel: func(panel ui.Element) {
			panel.Material(surfaceMaterial{Spec: s}).BorderWidth(0, 0, 0, 0)
		},
	}
	if len(style) > 0 && style[0] != nil {
		opts.Item = style[0]
	}
	return opts
}

// GlassGroup 把至多 8 个平铺 pane 合成一张玻璃表面，共享一次 backdrop 采样。
// 超过上限直接 panic，把误用暴露在开发阶段，而不是静默丢掉后面的 pane。
func GlassGroup(c *ui.Context, spec Spec, panes ...func(*ui.Context)) ui.Element {
	s := spec.normalized()
	if len(panes) > maxGroupPanes {
		panic("components: glass group supports at most 8 panes")
	}
	if s.Quality.effective() == QualityLite {
		row := ui.Row(c).Gap(s.Gap)
		row.Children(func() {
			for _, pane := range panes {
				cell := ui.Box(c).Radius(s.Radius).Padding(s.Padding).Material(surfaceMaterial{Spec: s})
				if pane != nil {
					cell.Children(func() { pane(c) })
				}
				cell.Grow(1)
			}
		})
		return row
	}

	g := glass.NewGroup(c)
	g.Style = s.Style
	g.Tint = s.Tint
	g.Clarity = s.Clarity
	g.Radius = s.Radius
	g.Merge = s.Merge
	g.Gap(s.Gap).Children(func() {
		for _, pane := range panes {
			cell := ui.Box(c).Radius(s.Radius).Padding(s.Padding)
			if pane != nil {
				cell.Children(func() { pane(c) })
			}
			cell.Grow(1)
			g.Pane(cell)
		}
	})
	return g.Element
}

// MorphState 是展开动画一端的几何与通透度。坐标是父容器内的 DIP。
type MorphState struct {
	X, Y, W, H float32
	Radius     float32
	Clarity    float32
}

// morphKey 区分 Morph 与其他动画，按键按元素隔离。
type morphKey struct{}

// Morph 让同一个玻璃元素在 from 与 to 之间变形。open 返回 true 时展开，
// 全程只有一个 backdrop effect，不会出现两层玻璃交叉淡入。
// 元素使用 Absolute 定位，调用方需要把它放在可定位的父容器里。
func Morph(c *ui.Context, spec Spec, from, to MorphState, open func() bool, build func(*ui.Context)) ui.Element {
	s := spec.normalized()
	e := ui.Box(c).Absolute()
	target := float32(0)
	if open != nil && open() {
		target = 1
	}
	p := e.Animate(morphKey{}, target, 220*time.Millisecond)
	e.Left(lerp(from.X, to.X, p)).Top(lerp(from.Y, to.Y, p))
	e.Size(lerp(from.W, to.W, p), lerp(from.H, to.H, p))
	e.Radius(lerp(from.Radius, to.Radius, p))
	s.Clarity = lerp(from.Clarity, to.Clarity, p)
	s.MinClarity = 0
	e.Material(surfaceMaterial{Spec: s})
	if build != nil {
		e.Children(func() { build(c) })
	}
	return e
}

// lerp 在 a 与 b 之间线性插值，t 由 Animate 限制在 [0, 1]。
func lerp(a, b, t float32) float32 { return a + (b-a)*t }

// BackdropOrb 是背景里的一块柔光色斑，给玻璃提供可折射的内容。
type BackdropOrb struct {
	X, Y, Size, Radius float32
	Color              ui.Color
}

// BackdropOptions 描述静态壁纸。
type BackdropOptions struct {
	From, To ui.Color
	Angle    float32
	Orbs     []BackdropOrb
}

// Backdrop 创建带 Cache 的静态背景层。玻璃每帧重采背景时只贴缓存位图，
// 不重新绘制渐变和色斑；需要动画的内容另放一层，不要放进这里。
func Backdrop(c *ui.Context, o BackdropOptions) ui.Element {
	from, to := o.From, o.To
	if from.A == 0 {
		from = ui.RGB(22, 26, 44)
	}
	if to.A == 0 {
		to = ui.RGB(86, 38, 92)
	}
	e := ui.Box(c).Absolute().Fill().Gradient(from, to, o.Angle).Cache()
	if len(o.Orbs) > 0 {
		e.Children(func() {
			for _, orb := range o.Orbs {
				ui.Box(c).Absolute().Left(orb.X).Top(orb.Y).Size(orb.Size, orb.Size).
					Radius(orb.Radius).Background(orb.Color)
			}
		})
	}
	return e
}
