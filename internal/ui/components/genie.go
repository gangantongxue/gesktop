package components

import (
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// GenieDirection 是面板吸入的方向。零值 GenieAuto 表示按触发按钮与面板的
// 实际位置推导；GenieUp 表示面板在按钮下方、向上吸入，其余同理。
type GenieDirection uint8

const (
	GenieAuto GenieDirection = iota
	GenieUp
	GenieDown
	GenieLeft
	GenieRight
)

// genieMenuPanelLabel 给主菜单面板一个稳定名字，便于测试检查真实面板边界。
const genieMenuPanelLabel = "Genie菜单面板"

// GenieSpec 描述把面板吸入触发按钮的参数。AnchorX/AnchorY 是没有触发
// 元素几何信息时的回退锚点，单位为面板自身坐标系里的 DIP。
type GenieSpec struct {
	Duration time.Duration
	// Direction 决定从哪一侧吸入；GenieAuto 会从按钮与面板的相对位置推导。
	Direction GenieDirection
	// AnchorGap 是收束点相对按钮对应边向面板方向偏移的距离，单位为 DIP。
	AnchorGap float32
	// AnchorX/AnchorY 只在按钮尚无布局时作为面板局部坐标回退。
	AnchorX, AnchorY float32
	// NearClose 是靠锚点一侧横向收成点的时间位置；FarClose 是远侧收成点
	// 的时间位置。两侧都从动画开始收窄，近侧先收完，远侧最后收进锚点。
	NearClose, FarClose float32
}

// DefaultGenieSpec 是菜单面板的默认参数：收束点落在按钮竖直中线下方，
// 两侧从动画开始同步收窄，近侧先收完，远侧最后收进锚点。
func DefaultGenieSpec() GenieSpec {
	return GenieSpec{
		Duration:  260 * time.Millisecond,
		Direction: GenieAuto,
		AnchorGap: 2,
		AnchorX:   14,
		AnchorY:   -5,
		NearClose: 0.75,
		FarClose:  1,
	}
}

// normalized 补全零值并把比例限制在 (0, 1]，避免出现除零或完全消失的中间态。
func (s GenieSpec) normalized() GenieSpec {
	d := DefaultGenieSpec()
	if s.Duration <= 0 {
		s.Duration = d.Duration
	}
	switch s.Direction {
	case GenieAuto, GenieUp, GenieDown, GenieLeft, GenieRight:
	default:
		s.Direction = GenieAuto
	}
	if s.AnchorGap <= 0 || s.AnchorGap > 100 {
		s.AnchorGap = d.AnchorGap
	}
	if s.AnchorX == 0 && s.AnchorY == 0 {
		s.AnchorX, s.AnchorY = d.AnchorX, d.AnchorY
	}
	s.NearClose = genieRatio(s.NearClose, d.NearClose)
	s.FarClose = genieRatio(s.FarClose, d.FarClose)
	if s.FarClose <= s.NearClose {
		s.FarClose = min(s.NearClose+0.1, 1)
	}
	return s
}

// genieVerticalAnchors 按按钮对齐方式给出上下展开时的横向锚点：Start 贴
// 可点击区域左边，End 贴右边，Center 对齐中心。mygo 的 AttachTo 会在空间
// 不足时自动翻到另一侧，因此左对齐放不下时自然变成右对齐。
func genieVerticalAnchors(align ui.Align, below bool) (at, self ui.Anchor) {
	switch align {
	case ui.Center:
		if below {
			return ui.AnchorBottom, ui.AnchorTop
		}
		return ui.AnchorTop, ui.AnchorBottom
	case ui.End:
		if below {
			return ui.AnchorBottomEnd, ui.AnchorTopEnd
		}
		return ui.AnchorTopEnd, ui.AnchorBottomEnd
	default:
		if below {
			return ui.AnchorBottomStart, ui.AnchorTopStart
		}
		return ui.AnchorTopStart, ui.AnchorBottomStart
	}
}

// genieMenuAnchors 返回菜单相对按钮的期望 attach 点、用于消除 mygo 默认
// gap 的无 margin 锚点组合。At/Self 被显式覆盖时，无 gap 组合跟随 At。
func genieMenuAnchors(d GenieDirection, align ui.Align) (at, self, noGapSelf ui.Anchor) {
	switch d {
	case GenieDown:
		at, self = genieVerticalAnchors(align, false)
	case GenieLeft:
		at, self = ui.AnchorTopEnd, ui.AnchorTopStart
	case GenieRight:
		at, self = ui.AnchorTopStart, ui.AnchorTopEnd
	default:
		at, self = genieVerticalAnchors(align, true)
	}
	return at, self, at
}

// genieMenuMargin 返回主面板相对按钮的间距，顺序为 top, right, bottom, left。
func genieMenuMargin(d GenieDirection, gap float32) [4]float32 {
	switch d {
	case GenieDown:
		return [4]float32{0, 0, gap, 0}
	case GenieLeft:
		return [4]float32{0, 0, 0, gap}
	case GenieRight:
		return [4]float32{0, gap, 0, 0}
	default:
		return [4]float32{gap, 0, 0, 0}
	}
}

// genieMenuMarginFor 在方向间距之外加入横向视觉对齐偏移。上下展开时，左
// 对齐把面板右移图标内缩量，右对齐把面板左移图标内缩量；翻转到另一侧时，
// mygo 会同时翻转 margin 的效果，仍然贴住按钮可见边缘。
func genieMenuMarginFor(d GenieDirection, align ui.Align, gap, visualInset float32) [4]float32 {
	margin := genieMenuMargin(d, gap)
	if visualInset <= 0 || d == GenieLeft || d == GenieRight {
		return margin
	}
	switch align {
	case ui.End:
		margin[1] += visualInset
	case ui.Start:
		margin[3] += visualInset
	}
	return margin
}

// genieDirectionVector 把方向变成 shader 里的单位方向，指向收束边。
func genieDirectionVector(d GenieDirection) [2]float32 {
	switch d {
	case GenieDown:
		return [2]float32{0, 1}
	case GenieLeft:
		return [2]float32{-1, 0}
	case GenieRight:
		return [2]float32{1, 0}
	default:
		return [2]float32{0, -1}
	}
}

// effectiveGenieDirection 从按钮与面板的实际位置推导吸入方向。窗口边缘使
// 菜单翻转到另一侧时，动画仍会朝按钮吸入；没有几何信息时回退到 GenieUp。
func effectiveGenieDirection(box, triggerBox ui.Rect, preferred GenieDirection) GenieDirection {
	if preferred != GenieAuto || triggerBox.W <= 0 || triggerBox.H <= 0 {
		if preferred == GenieAuto {
			return GenieUp
		}
		return preferred
	}
	// 用两框之间的实际空隙判断方向；宽面板的中心可能偏到一侧，不能只看中心。
	const overlapping float32 = -1
	verticalGap, verticalBelow := overlapping, true
	if box.Y >= triggerBox.Y+triggerBox.H {
		verticalGap, verticalBelow = box.Y-triggerBox.Y-triggerBox.H, true
	} else if box.Y+box.H <= triggerBox.Y {
		verticalGap, verticalBelow = triggerBox.Y-box.Y-box.H, false
	}
	horizontalGap, horizontalRight := overlapping, true
	if box.X >= triggerBox.X+triggerBox.W {
		horizontalGap, horizontalRight = box.X-triggerBox.X-triggerBox.W, true
	} else if box.X+box.W <= triggerBox.X {
		horizontalGap, horizontalRight = triggerBox.X-box.X-box.W, false
	}
	switch {
	case verticalGap < 0:
		if horizontalGap < 0 {
			return GenieUp
		}
		if horizontalRight {
			return GenieLeft
		}
		return GenieRight
	case horizontalGap < 0 || verticalGap <= horizontalGap:
		if verticalBelow {
			return GenieUp
		}
		return GenieDown
	default:
		if horizontalRight {
			return GenieLeft
		}
		return GenieRight
	}
}

// genieAnchorPoint 把收束点换算成面板局部坐标：按钮对应边的中点加 AnchorGap。
// 按钮还没有布局时才回退到 spec 里的手动锚点。
func genieAnchorPoint(box, triggerBox ui.Rect, spec GenieSpec) [2]float32 {
	spec = spec.normalized()
	if triggerBox.W <= 0 || triggerBox.H <= 0 {
		return [2]float32{spec.AnchorX, spec.AnchorY}
	}
	dir := effectiveGenieDirection(box, triggerBox, spec.Direction)
	var x, y float32
	switch dir {
	case GenieDown:
		x = triggerBox.X + triggerBox.W*0.5
		y = triggerBox.Y - spec.AnchorGap
	case GenieLeft:
		x = triggerBox.X + triggerBox.W + spec.AnchorGap
		y = triggerBox.Y + triggerBox.H*0.5
	case GenieRight:
		x = triggerBox.X - spec.AnchorGap
		y = triggerBox.Y + triggerBox.H*0.5
	default:
		x = triggerBox.X + triggerBox.W*0.5
		y = triggerBox.Y + triggerBox.H + spec.AnchorGap
	}
	return [2]float32{x - box.X, y - box.Y}
}

// animation 把进度从当前值带向 target：吸入用 EaseIn，出现用 EaseOut，
// 因此出现正好是吸入的时间倒放。mygo 的 AnimateTo 负责推进与停止帧请求。
func (s GenieSpec) animation(target float32) ui.Animation {
	s = s.normalized()
	if target >= 1 {
		return ui.Animation{Duration: s.Duration, Ease: ui.EaseIn}
	}
	return ui.Animation{Duration: s.Duration, Ease: ui.EaseOut}
}

// genieRatio 接受 0 到 1 的比例，零值按默认值处理。
func genieRatio(v, def float32) float32 {
	if v <= 0 || v > 1 {
		return def
	}
	return v
}

// genieSource 把 mygo glass 的采样逻辑与四向吸入形变合在同一次绘制中：
// 先把输出像素反向映射到源像素，再用映射后的坐标读取背景与元素内容。
// 形变只有沿收束轴的位移和横向的持续收窄，没有任何旋转或斜切。
const genieSource = `package main

var T float
var Anchor vec2
var Direction vec2
var NearClose float
var FarClose float
var Radius float
var Bezel float
var Refraction float
var Rim float
var RimWidth float
var Tone vec4
var Tint vec4
var Light vec2
var Opaque float
var Surface vec3

func genieSDRound(p vec2, b vec2, r float) float {
	r = min(r, min(b.x, b.y) * 0.5)
	d := abs(p) - b + vec2(r)
	m := vec2(max(d.x, 0.0), max(d.y, 0.0))
	return length(m) + min(max(d.x, d.y), 0.0) - r
}

func genieNormal(p vec2, b vec2, r float) vec2 {
	r = min(r, min(b.x, b.y) * 0.5)
	d := abs(p) - b + vec2(r)
	m := vec2(max(d.x, 0.0), max(d.y, 0.0))
	if length(m) > 0.0 {
		return sign(p) * m / length(m)
	}
	if d.x > d.y {
		return vec2(sign(p.x), 0.0)
	}
	return vec2(0.0, sign(p.y))
}

func genieLens(t float, bezel float) float {
	if bezel <= 0.0 || t >= bezel {
		return 0.0
	}
	u := 1.0 - max(t, 0.0) / bezel
	v := 1.0 - u*u*u*u
	a := sqrt(v * sqrt(v))
	b := u * u * u
	n := sqrt(a*a + b*b)
	s := b / n
	c := a / n
	st := s / 1.5
	ct := sqrt(1.0 - st*st)
	return (s*ct - c*st) / (c*ct + s*st) / 1.1180340
}

func genieToneMap(c vec3, tone vec4) vec3 {
	l := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
	t := tone.x + (tone.y-tone.x)*(1.0-pow(max(1.0-l, 0.0), tone.z))
	k := (tone.y - tone.x) * tone.w
	return clamp(t + (c - vec3(l, l, l))*k, vec3(0.0, 0.0, 0.0), vec3(1.0, 1.0, 1.0))
}

// genieWidth 给出从收束边(v=0)到远边(v=1)的横向压缩比例：每个横向切片
// 都从动画开始收窄，近侧在 NearClose 收完，远侧在 FarClose 收完。
func genieWidth(v float, t float) float {
	profile := smoothstep(0.0, 1.0, 1.0 - v)
	end := mix(FarClose, NearClose, profile)
	return 1.0 - smoothstep(0.0, max(end, 0.01), t)
}

// genieMap 是输出像素到面板源像素的反向映射。Direction 指向收束边，四个
// 方向共用同一条压缩曲线；只做沿轴的位移和垂直轴的压缩，没有旋转或斜切。
func genieMap(pos vec2) vec2 {
	size := rectSize()
	t := clamp(T, 0.0, 1.0)
	if Direction.y < -0.5 {
		top := mix(0.0, Anchor.y, t)
		bottom := mix(size.y, Anchor.y, t)
		span := max(bottom - top, 1.0)
		v := clamp((pos.y - top) / span, 0.0, 1.0)
		return vec2(Anchor.x + (pos.x - Anchor.x) / max(genieWidth(v, t), 0.04), v * size.y)
	}
	if Direction.y > 0.5 {
		bottom := mix(size.y, Anchor.y, t)
		top := mix(0.0, Anchor.y, t)
		span := max(bottom - top, 1.0)
		v := clamp((bottom - pos.y) / span, 0.0, 1.0)
		return vec2(Anchor.x + (pos.x - Anchor.x) / max(genieWidth(v, t), 0.04), (1.0 - v) * size.y)
	}
	if Direction.x < -0.5 {
		left := mix(0.0, Anchor.x, t)
		right := mix(size.x, Anchor.x, t)
		span := max(right - left, 1.0)
		v := clamp((pos.x - left) / span, 0.0, 1.0)
		return vec2(v * size.x, Anchor.y + (pos.y - Anchor.y) / max(genieWidth(v, t), 0.04))
	}
	right := mix(size.x, Anchor.x, t)
	left := mix(0.0, Anchor.x, t)
	span := max(right - left, 1.0)
	v := clamp((right - pos.x) / span, 0.0, 1.0)
	return vec2((1.0 - v) * size.x, Anchor.y + (pos.y - Anchor.y) / max(genieWidth(v, t), 0.04))
}

func LayerEffect(pos vec2) vec4 {
	size := rectSize()
	// mygo 已经按效果区域的 inset 把 pos 换算成面板盒内的 DIP 坐标，
	// 这里直接映射，不能再减一次 inset。
	q := genieMap(pos)
	half := size * 0.5
	sdf := genieSDRound(q - half, half, Radius)
	t := max(-sdf, 0.0)
	alpha := clamp(t + 0.5, 0.0, 1.0)
	if t <= 0.0 {
		return vec4(0.0, 0.0, 0.0, 0.0)
	}

	n := vec2(0.0, 0.0)
	if t < Bezel || t < 3.0*RimWidth {
		n = genieNormal(q - half, half, Radius)
	}
	sp := q
	if t < Bezel {
		sp -= n * (Refraction * genieLens(t, Bezel))
	}

	bg := Surface
	if Opaque < 0.5 {
		// sp 与 LayerEffect 的 pos 一样是面板盒内坐标，backdropSample 直接使用。
		c := genieToneMap(backdropSample(sp).rgb, Tone)
		c += (Tint.rgb - c) * Tint.a
		if Rim > 0.0 && t < 3.0*RimWidth {
			r := t / RimWidth
			a := Rim * exp(-r*r)
			l := abs(n.x*Light.x + n.y*Light.y)
			c += (vec3(l, l, l) - c) * a
		}
		bg = c
	}

	content := layerSample(q)
	out := bg*(1.0-content.a) + content.rgb
	fade := 1.0 - smoothstep(0.82, 1.0, T)
	return vec4(out*alpha*fade, alpha*fade)
}
`

const genieLayerMargin = 8

var (
	genieShader    *shader.Shader
	genieT         shader.Uniform
	genieAnchor    shader.Uniform
	genieDirection shader.Uniform
	genieNearClose shader.Uniform
	genieFarClose  shader.Uniform
	genieRadius    shader.Uniform
	genieBezel     shader.Uniform
	genieRefract   shader.Uniform
	genieRim       shader.Uniform
	genieRimW      shader.Uniform
	genieTone      shader.Uniform
	genieTint      shader.Uniform
	genieLight     shader.Uniform
	genieOpaque    shader.Uniform
	genieSurface   shader.Uniform
	genieKey       struct{}

	initGenieShader = sync.OnceFunc(func() {
		genieShader = shader.MustCompile(genieSource)
		genieT = genieShader.Uniform("T")
		genieAnchor = genieShader.Uniform("Anchor")
		genieDirection = genieShader.Uniform("Direction")
		genieNearClose = genieShader.Uniform("NearClose")
		genieFarClose = genieShader.Uniform("FarClose")
		genieRadius = genieShader.Uniform("Radius")
		genieBezel = genieShader.Uniform("Bezel")
		genieRefract = genieShader.Uniform("Refraction")
		genieRim = genieShader.Uniform("Rim")
		genieRimW = genieShader.Uniform("RimWidth")
		genieTone = genieShader.Uniform("Tone")
		genieTint = genieShader.Uniform("Tint")
		genieLight = genieShader.Uniform("Light")
		genieOpaque = genieShader.Uniform("Opaque")
		genieSurface = genieShader.Uniform("Surface")
	})
)

// genieToneValue 对应 mygo glass 的三档插值：frost、mid、clear。
type genieToneValue struct{ frost, mid, clear float32 }

func (v genieToneValue) at(k float32) float32 {
	if k <= 0.5 {
		return v.frost + (v.mid-v.frost)*k*2
	}
	return v.mid + (v.clear-v.mid)*(k-0.5)*2
}

// 这些常量与 mygo plugins/glass 的 paneMaterial 一致；移植到 shader 侧是为了
// 在形变后的坐标上重新采样，同时保持静止时的玻璃外观。
var (
	geniePaneBezel = genieToneValue{36, 48, 48}
	geniePaneBlur  = genieToneValue{10, 5, 2}
	geniePaneRim   = genieToneValue{0.35, 0.5, 0.5}
	genieLightLow  = genieToneValue{0.541, 0.35, 0.2}
	genieDarkLow   = genieToneValue{0.15, 0.15, 0.1}
	genieDarkHigh  = genieToneValue{0.51, 0.6, 0.85}
)

// genieGlassParams 是每帧从面板尺寸、缩放、主题和系统偏好算出的玻璃参数。
// 尺寸与缩放只在绘制时可知，因此不能提前存进状态。
type genieGlassParams struct {
	bezel, refraction, rim, rimWidth, blur float32
	tone, tint                             [4]float32
	light                                  [2]float32
	surface                                [3]float32
	opaque                                 bool
}

func genieGlassFor(s Spec, box ui.Rect, p *ui.Painter) genieGlassParams {
	pref := p.Preferences()
	theme := p.Theme()
	s = s.normalized()
	out := genieGlassParams{light: [2]float32{0, 1}}

	surface := theme.Surface
	if s.Style == glass.Clear {
		surface = theme.Background
	}
	if pref.ReduceTransparency {
		out.opaque = true
		out.surface = genieColorVector(surface)
		return out
	}

	m := min(box.W, box.H)
	f := min(max((m-100)/100, 0), 1)
	f = f * f * (3 - 2*f)
	k := min(max(s.Clarity, 0), 1)
	at := func(v genieToneValue) float32 { return v.frost + (v.at(k)-v.frost)*f }

	bezel := min(at(geniePaneBezel), m/2)
	// 原生 glass 的参数以设备像素计，Kage shader 的坐标和 Options 都以 DIP 计，
	// 因此这里不能再乘 Scale（shader 后端会自己换算 blur）。
	scale := p.Scale()
	out.bezel = bezel
	out.refraction = 1.6 * bezel
	out.rim = at(geniePaneRim)
	out.rimWidth = 1 / scale
	if pref.HighContrast {
		out.rim = min(out.rim+0.15, 1)
		out.rimWidth = max(out.rimWidth, 1.5/scale)
	}

	switch {
	case s.Style == glass.Clear:
		out.blur = 1
		out.tone = [4]float32{0.125, 1.082, 1, 1}
	case theme.Dark:
		out.blur = min(max(m*0.035, 1), at(geniePaneBlur))
		out.tone = [4]float32{at(genieDarkLow), at(genieDarkHigh), 2, 2.2}
	default:
		out.blur = min(max(m*0.035, 1), at(geniePaneBlur))
		out.tone = [4]float32{at(genieLightLow), 1, 1.2, 1}
	}

	if s.Tint.A > 0 {
		tint, _ := p.EffectColor(s.Tint)
		tint[3] = min(tint[3]*0.88, 1)
		out.tint = tint
	}
	return out
}

func genieColorVector(c ui.Color) [3]float32 {
	return [3]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255}
}

// genieClearMaterial 占住元素的 material 填充位但不画任何东西：玻璃由
// effect 自己绘制，下面的材质必须留空，否则会出现两层玻璃。
type genieClearMaterial struct{}

func (genieClearMaterial) PaintMaterial(*ui.Painter, ui.Rect, [4]float32) {}

// GenieState 保存跨帧的开合进度；它必须挂在触发元素上，而不是每次重建。
// t 由 mygo 的 AnimateTo 推进：0 为正常面板，1 为完全吸入。
type GenieState struct {
	want, closing bool
	// reopen 表示本帧按钮被点击收起，需要让 mygo 先清掉旧面板再同帧重新挂回，
	// 否则面板会在收起的第一帧消失，下一帧才回来形成闪烁。
	reopen  bool
	t       float32
	fx      *genieEffect
	glass   Spec
	trigger ui.Element
	// once 非 nil 时处于一次性播放（窗口快照吸入/倒放），与菜单开合状态机互斥。
	once    bool
	onceTo  float32
	onceEnd bool
}

// NewGenieState 创建一份 Genie 状态与复用的着色器效果。初始 t=1，让第一次
// 打开从“完全吸入”倒放出来。
func NewGenieState() *GenieState {
	initGenieShader()
	s := &GenieState{t: 1, glass: PanelSpec()}
	values := genieShader.NewValues()
	s.fx = &genieEffect{state: s, values: values}
	return s
}

// BindTrigger 让状态知道收束点该跟随哪个触发元素。每帧从它的 Bounds 计算
// 按钮竖直中线下方的位置，避免把锚点写死在面板坐标里。
func (s *GenieState) BindTrigger(trigger ui.Element) {
	if s != nil {
		s.trigger = trigger
	}
}

// BeginClose 在构建帧前记下按钮点击的收起意图。mygo 会在同帧因按钮再次
// 按下移除面板，因此这里先切到 closing，并标记本帧要把面板重新挂回；
// 动画目标仍由 Sync 统一推进，避免两处改动画状态。
func (s *GenieState) BeginClose() {
	if s == nil || !s.want || s.closing {
		return
	}
	s.want, s.closing, s.reopen = false, true, true
}

// Sync 在构建面板前调用：推进进度动画，并返回本帧应该交给 mygo 的 Open。
// 关闭意图会先暂存，让面板带着形变播完再真正移除。
func (s *GenieState) Sync(trigger ui.Element, open bool, spec GenieSpec) bool {
	if !open && s.want && !s.closing {
		// 菜单在别处被关掉，仍然要走吸入动画。
		s.want, s.closing = false, true
	}
	target := float32(1)
	if s.want && !s.closing {
		target = 0
	}
	s.t = trigger.AnimateTo(genieKey, target, spec.animation(target))
	if s.closing && s.reopen {
		// 收起点击帧给 mygo 传 false：它先按应用意图清掉旧面板，又因按钮
		// 的 press 在同帧重新打开，面板不会空一帧，t 从 0 连续长出来。
		s.reopen = false
		return false
	}
	if s.closing && s.t >= 1 {
		// 本帧 AnimateTo 才到达终点：让 mygo 真正关闭菜单。
		s.closing = false
		open = false
	} else if s.closing {
		open = true
	}
	return open
}

// Commit 在 mygo 回写 Open 后调用：把用户的点击意图记下来，并在需要时
// 重新设定动画目标。返回值是本帧最终应保留的 Open。
func (s *GenieState) Commit(trigger ui.Element, open bool, spec GenieSpec) bool {
	if s.closing {
		if !open {
			// 吸入途中再次点击按钮：取消关闭，倒放回正常面板。
			s.closing, s.want = false, true
			s.t = trigger.AnimateTo(genieKey, 0, spec.animation(0))
			open = true
		}
		return open
	}
	if open == s.want {
		return open
	}
	s.want = open
	if open {
		s.t = trigger.AnimateTo(genieKey, 0, spec.animation(0))
	} else {
		s.closing = true
		s.t = trigger.AnimateTo(genieKey, 1, spec.animation(1))
		// 下一帧先把菜单画回来，再播吸入。
		open = true
	}
	return open
}

// Animating 报告当前是否有形变在播放。effect 本身整段可见期都在，
// 不用在起止时切换材质。
func (s *GenieState) Animating() bool { return s.t > 0 }

// Progress 返回当前形变进度：0 为正常，1 为完全吸入。
func (s *GenieState) Progress() float32 { return s.t }

// SetGlass 换掉形变使用的玻璃预设；窗口快照要用它指定收束圆角，
// 而不是面板预设的 22 DIP。
func (s *GenieState) SetGlass(spec Spec) {
	if s != nil {
		s.glass = spec.normalized()
	}
}

// StartOnce 让形变从 from 一次性走到 to，用于窗口快照的吸入（0→1）与
// 倒放（1→0）。它与 Sync/Commit 的菜单开合状态机互斥：播完前不要再调用
// 那两个方法。trigger 只承载 AnimateTo 的动画通道，不参与锚点计算——
// 收束点由 GenieSpec.AnchorX/AnchorY 给出，因为触发元素在另一个窗口里。
func (s *GenieState) StartOnce(trigger ui.Element, from, to float32) {
	if s == nil {
		return
	}
	s.once, s.onceEnd = true, false
	s.onceTo = to
	s.t = trigger.Jump(genieKey, from)
}

// StepOnce 推进一次性播放，返回当前进度与是否已到终点。
func (s *GenieState) StepOnce(trigger ui.Element, spec GenieSpec) (float32, bool) {
	if s == nil {
		return 1, true
	}
	if !s.once {
		return s.t, s.onceEnd
	}
	s.t = trigger.AnimateTo(genieKey, s.onceTo, spec.animation(s.onceTo))
	if s.t == s.onceTo || trigger.Arrived(genieKey) {
		s.once, s.onceEnd = false, true
		return s.t, true
	}
	return s.t, false
}

// genieEffect 每帧把进度与玻璃参数写入 uniform；帧请求由 AnimateTo 负责，
// 静息时不请求。
type genieEffect struct {
	state  *GenieState
	values *shader.Values
	effect shader.Effect
	spec   GenieSpec
}

func (fx *genieEffect) EffectMargin() ui.Point {
	return ui.Point{X: genieLayerMargin, Y: genieLayerMargin}
}

// anchor 把收束点换算成面板局部坐标，实际方向由按钮与面板位置决定。
func (fx *genieEffect) anchor(box ui.Rect) [2]float32 {
	var triggerBox ui.Rect
	if fx.state.trigger.Valid() {
		triggerBox = fx.state.trigger.Bounds()
	}
	return genieAnchorPoint(box, triggerBox, fx.spec)
}

func (fx *genieEffect) PaintEffect(p *ui.Painter, box ui.Rect, content *ui.Bitmap, inset ui.Point) {
	state := fx.state
	spec := fx.spec.normalized()
	glassParams := genieGlassFor(state.glass, box, p)
	opaque := float32(0)
	if glassParams.opaque {
		opaque = 1
	}
	anchor := fx.anchor(box)
	var triggerBox ui.Rect
	if state.trigger.Valid() {
		triggerBox = state.trigger.Bounds()
	}
	dir := effectiveGenieDirection(box, triggerBox, spec.Direction)
	vec := genieDirectionVector(dir)
	fx.values.Float(genieT, state.t).Vec2(genieAnchor, anchor[0], anchor[1]).
		Vec2(genieDirection, vec[0], vec[1]).
		Float(genieNearClose, spec.NearClose).Float(genieFarClose, spec.FarClose).
		Float(genieRadius, state.glass.normalized().Radius).
		Float(genieBezel, glassParams.bezel).Float(genieRefract, glassParams.refraction).
		Float(genieRim, glassParams.rim).Float(genieRimW, glassParams.rimWidth).
		Vec4(genieTone, glassParams.tone[0], glassParams.tone[1], glassParams.tone[2], glassParams.tone[3]).
		Vec4(genieTint, glassParams.tint[0], glassParams.tint[1], glassParams.tint[2], glassParams.tint[3]).
		Vec2(genieLight, glassParams.light[0], glassParams.light[1]).
		Vec3(genieSurface, glassParams.surface[0], glassParams.surface[1], glassParams.surface[2]).
		Float(genieOpaque, opaque)

	fx.effect = genieShader.Effect(shader.Options{
		Values:          fx.values,
		MaxSampleOffset: ui.Point{X: genieLayerMargin, Y: genieLayerMargin},
		BackdropBlur:    glassParams.blur,
	})
	fx.effect.PaintEffect(p, box, content, inset)
}

// Genie 给任意元素挂上吸入/倒放动画。调用方负责让 state 跨帧存活；需要收束
// 点跟随按钮时先调用 state.BindTrigger(trigger)，真玻璃请用 GeniePanel。
func Genie(e ui.Element, state *GenieState, spec GenieSpec) {
	if state == nil {
		state = NewGenieState()
	}
	state.fx.spec = spec.normalized()
	e.Effect(state.fx)
}

// GeniePanel 是弹出面板的便捷封装：Full 档全程用 shader 画玻璃并把内容
// 一起形变，t=0 时映射为恒等；Lite 档保持原来的低成本填充。
func GeniePanel(panel ui.Element, state *GenieState, spec GenieSpec, s Spec) {
	s = s.normalized()
	panel.Radius(s.Radius).BorderWidth(0, 0, 0, 0).NoShadow()
	if s.Quality.effective() == QualityLite {
		panel.Material(surfaceMaterial{Spec: s})
		panel.Effect(nil)
		return
	}
	if state == nil {
		state = NewGenieState()
	}
	state.glass = s
	panel.Material(genieClearMaterial{})
	Genie(panel, state, spec)
}

// GenieMenuConfig 是接入 Genie 菜单所需的全部参数。
// Glass 决定面板材质；Genie 决定吸入方向、速度和间距；At/Self 可覆盖由
// 方向推导的对齐；Build 填充菜单项。零值 Genie 使用默认配置。
type GenieMenuConfig struct {
	Glass Spec
	Genie GenieSpec
	// Align 是按钮在容器里的对齐方式，决定菜单横向对齐；默认是 ui.Start，
	// 即菜单贴按钮可点击区域的左边。ui.End 贴右边，ui.Center 居中。经
	// GlassMenuButtonWith 接入时会自动跟随按钮自身的对齐。
	Align ui.Align
	// VisualInset 是额外的横向内缩量，用于把面板边缘从按钮盒对齐到图标等
	// 可见内容边缘；默认 0，即直接贴按钮的可点击区域。
	VisualInset float32
	At, Self    ui.Anchor
	Build       func(*ui.Menu)
}

// GenieMenuOptions 让自绘菜单面板使用吸入动画。state 必须跨帧保存，trigger
// 用来实时计算按钮对应边上的收束点；style 可在主题绘制菜单行后调整样式。
// 主面板会贴近按钮并按方向对齐，子菜单保持 mygo 的默认行为。
func GenieMenuOptions(trigger ui.Element, state *GenieState, cfg GenieMenuConfig, style ...func(ui.Element)) ui.PopoverMenuButtonOptions {
	if state != nil {
		state.BindTrigger(trigger)
	}
	gspec := cfg.Genie.normalized()
	preferred := effectiveGenieDirection(ui.Rect{}, ui.Rect{}, gspec.Direction)
	at, self, noGapSelf := genieMenuAnchors(preferred, cfg.Align)
	if cfg.At != 0 || cfg.Self != 0 {
		at, self = cfg.At, cfg.Self
		noGapSelf = at
	}
	margin := genieMenuMarginFor(preferred, cfg.Align, gspec.AnchorGap, cfg.VisualInset)
	if cfg.At != 0 || cfg.Self != 0 {
		margin = genieMenuMargin(preferred, gspec.AnchorGap)
	}
	firstPanel := true
	opts := ui.PopoverMenuButtonOptions{
		At:   at,
		Self: noGapSelf,
		Panel: func(panel ui.Element) {
			if firstPanel {
				firstPanel = false
				panel.Label(genieMenuPanelLabel).
					AttachTo(trigger, at, self).
					Margin(margin[0], margin[1], margin[2], margin[3])
			}
			GeniePanel(panel, state, gspec, cfg.Glass)
		},
	}
	if len(style) > 0 && style[0] != nil {
		opts.Item = style[0]
	}
	return opts
}
