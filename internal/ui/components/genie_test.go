package components

import (
	"image"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestGenieStateOneShot 覆盖窗口快照吸入用的一次性播放入口：
// 从起点跳到终点、中途不停帧、到点后报告完成，之后不再推进。
func TestGenieStateOneShot(t *testing.T) {
	state := NewGenieState()
	spec := GenieSpec{
		Duration:  120 * time.Millisecond,
		Direction: GenieDown,
		AnchorX:   100,
		AnchorY:   110,
	}

	var (
		started  bool
		arrived  bool
		progress float32
	)
	tt := ui.NewTester(func(c *ui.Context) {
		box := ui.Box(c).Key("snapshot").Fill()
		if !started {
			started = true
			state.StartOnce(box, 0, 1)
		}
		Genie(box, state, spec)
		_, done := state.StepOnce(box, spec)
		progress = state.Progress()
		if done {
			arrived = true
		}
	}, 200, 120)

	tt.Frame()
	if progress != 0 {
		t.Fatalf("first frame progress = %v, want 0 (jump to the start)", progress)
	}
	if arrived {
		t.Fatal("one-shot reported done on its first frame")
	}
	if !tt.FramePending() {
		t.Fatal("one-shot asked for no frame")
	}

	tt.Advance(spec.Duration / 2)
	if arrived {
		t.Fatal("one-shot reported done halfway through")
	}
	if progress <= 0 || progress >= 1 {
		t.Fatalf("midway progress = %v, want strictly between 0 and 1", progress)
	}
	if !tt.FramePending() {
		t.Fatal("one-shot stopped asking for frames before its duration")
	}

	tt.Advance(spec.Duration)
	if !arrived {
		t.Fatal("one-shot never arrived at its target")
	}
	if progress < 0.99 {
		t.Fatalf("final progress = %v, want ~1", progress)
	}
	if tt.FramePending() {
		t.Fatal("one-shot keeps asking for frames after it ends")
	}
}

func TestGenieSpecNormalized(t *testing.T) {
	d := DefaultGenieSpec()
	if got := (GenieSpec{}).normalized(); got != d {
		t.Fatalf("zero spec = %+v, want defaults %+v", got, d)
	}
	custom := GenieSpec{
		Direction: GenieDown,
		Duration:  80 * time.Millisecond,
		AnchorGap: 1,
		AnchorX:   -3,
		AnchorY:   5,
		NearClose: 0.6,
		FarClose:  0.8,
	}
	if got := custom.normalized(); got != custom {
		t.Fatalf("custom spec = %+v, want %+v", got, custom)
	}
	bad := GenieSpec{Direction: 99, Duration: -1, AnchorGap: 200, NearClose: 3, FarClose: -1}
	want := GenieSpec{
		Direction: GenieAuto,
		Duration:  d.Duration,
		AnchorGap: d.AnchorGap,
		AnchorX:   d.AnchorX,
		AnchorY:   d.AnchorY,
		NearClose: d.NearClose,
		FarClose:  d.FarClose,
	}
	if got := bad.normalized(); got != want {
		t.Fatalf("out-of-range spec = %+v, want %+v", got, want)
	}
	crossed := GenieSpec{NearClose: 0.9, FarClose: 0.8}.normalized()
	if crossed.FarClose <= crossed.NearClose {
		t.Fatalf("far close %v must be after near close %v", crossed.FarClose, crossed.NearClose)
	}
}

func TestGenieSpecAnimationReverse(t *testing.T) {
	s := GenieSpec{Duration: 90 * time.Millisecond}.normalized()
	enter, exit := s.animation(0), s.animation(1)
	if enter.Duration != s.Duration || exit.Duration != s.Duration {
		t.Fatalf("durations = %v, %v, want %v", enter.Duration, exit.Duration, s.Duration)
	}
	if enter.Ease == nil || exit.Ease == nil {
		t.Fatal("enter and exit easings must both be set")
	}
	for _, p := range []float32{0, 0.1, 0.25, 0.5, 0.75, 0.9, 1} {
		// 出现时进度从 1 降到 0，等价于吸入进度的时间倒放。
		got, want := 1-enter.Ease(p), exit.Ease(1-p)
		if math.Abs(float64(got-want)) > 1e-5 {
			t.Fatalf("at %v: enter = %v, reversed exit = %v", p, got, want)
		}
	}
}

func TestGenieAnchors(t *testing.T) {
	tests := []struct {
		name      string
		direction GenieDirection
		trigger   ui.Rect
		panel     ui.Rect
		want      [2]float32
	}{
		{
			name:      "up below button",
			direction: GenieUp,
			trigger:   ui.Rect{X: 10, Y: 2, W: 28, H: 28},
			panel:     ui.Rect{X: 10, Y: 40, W: 180, H: 80},
			want:      [2]float32{14, -8},
		},
		{
			name:      "down above button",
			direction: GenieDown,
			trigger:   ui.Rect{X: 10, Y: 100, W: 28, H: 28},
			panel:     ui.Rect{X: 10, Y: 40, W: 180, H: 50},
			want:      [2]float32{14, 58},
		},
		{
			name:      "left beside button",
			direction: GenieLeft,
			trigger:   ui.Rect{X: 100, Y: 10, W: 28, H: 28},
			panel:     ui.Rect{X: 140, Y: 10, W: 180, H: 50},
			want:      [2]float32{-10, 14},
		},
		{
			name:      "right beside button",
			direction: GenieRight,
			trigger:   ui.Rect{X: 140, Y: 10, W: 28, H: 28},
			panel:     ui.Rect{X: 60, Y: 10, W: 70, H: 50},
			want:      [2]float32{78, 14},
		},
		{
			name:      "auto below button",
			direction: GenieAuto,
			trigger:   ui.Rect{X: 10, Y: 2, W: 28, H: 28},
			panel:     ui.Rect{X: 10, Y: 40, W: 180, H: 80},
			want:      [2]float32{14, -8},
		},
		{
			name:      "auto above button",
			direction: GenieAuto,
			trigger:   ui.Rect{X: 10, Y: 100, W: 28, H: 28},
			panel:     ui.Rect{X: 10, Y: 40, W: 180, H: 50},
			want:      [2]float32{14, 58},
		},
		{
			name:      "auto right of button",
			direction: GenieAuto,
			trigger:   ui.Rect{X: 100, Y: 10, W: 28, H: 28},
			panel:     ui.Rect{X: 140, Y: 10, W: 180, H: 50},
			want:      [2]float32{-10, 14},
		},
		{
			name:      "auto left of button",
			direction: GenieAuto,
			trigger:   ui.Rect{X: 140, Y: 10, W: 28, H: 28},
			panel:     ui.Rect{X: 60, Y: 10, W: 70, H: 50},
			want:      [2]float32{78, 14},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := GenieSpec{Direction: tt.direction, AnchorGap: 2, AnchorX: 7, AnchorY: 9}
			got := genieAnchorPoint(tt.panel, tt.trigger, spec)
			if math.Abs(float64(got[0]-tt.want[0])) > 1e-5 || math.Abs(float64(got[1]-tt.want[1])) > 1e-5 {
				t.Fatalf("anchor = %v, want %v", got, tt.want)
			}
		})
	}

	fallback := genieAnchorPoint(ui.Rect{X: 10, Y: 40}, ui.Rect{}, GenieSpec{AnchorX: 7, AnchorY: 9})
	if fallback != [2]float32{7, 9} {
		t.Fatalf("anchor without trigger = %v, want [7 9]", fallback)
	}
}

func TestGenieMenuAnchors(t *testing.T) {
	tests := []struct {
		name                string
		direction           GenieDirection
		align               ui.Align
		at, self, noGapSelf ui.Anchor
	}{
		{"up", GenieUp, ui.Start, ui.AnchorBottomStart, ui.AnchorTopStart, ui.AnchorBottomStart},
		{"down", GenieDown, ui.Start, ui.AnchorTopStart, ui.AnchorBottomStart, ui.AnchorTopStart},
		{"left", GenieLeft, ui.Start, ui.AnchorTopEnd, ui.AnchorTopStart, ui.AnchorTopEnd},
		{"right", GenieRight, ui.Start, ui.AnchorTopStart, ui.AnchorTopEnd, ui.AnchorTopStart},
		{"up end", GenieUp, ui.End, ui.AnchorBottomEnd, ui.AnchorTopEnd, ui.AnchorBottomEnd},
		{"down end", GenieDown, ui.End, ui.AnchorTopEnd, ui.AnchorBottomEnd, ui.AnchorTopEnd},
		{"up center", GenieUp, ui.Center, ui.AnchorBottom, ui.AnchorTop, ui.AnchorBottom},
		{"down center", GenieDown, ui.Center, ui.AnchorTop, ui.AnchorBottom, ui.AnchorTop},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			at, self, noGapSelf := genieMenuAnchors(tt.direction, tt.align)
			if at != tt.at || self != tt.self || noGapSelf != tt.noGapSelf {
				t.Fatalf("anchors = (%v, %v, %v), want (%v, %v, %v)",
					at, self, noGapSelf, tt.at, tt.self, tt.noGapSelf)
			}
			margin := genieMenuMargin(tt.direction, 2)
			switch tt.direction {
			case GenieUp:
				if margin != [4]float32{2, 0, 0, 0} {
					t.Fatalf("up margin = %v", margin)
				}
			case GenieDown:
				if margin != [4]float32{0, 0, 2, 0} {
					t.Fatalf("down margin = %v", margin)
				}
			case GenieLeft:
				if margin != [4]float32{0, 0, 0, 2} {
					t.Fatalf("left margin = %v", margin)
				}
			case GenieRight:
				if margin != [4]float32{0, 2, 0, 0} {
					t.Fatalf("right margin = %v", margin)
				}
			}
		})
	}
}

// TestGenieMenuVisualInsetMargin 验证视觉内缩只作用在上下展开，并按对齐写到
// 对应侧的 margin；左右展开仍用原方向间距。
func TestGenieMenuVisualInsetMargin(t *testing.T) {
	tests := []struct {
		name      string
		direction GenieDirection
		align     ui.Align
		want      [4]float32
	}{
		{"start above", GenieUp, ui.Start, [4]float32{2, 0, 0, 3}},
		{"end above", GenieUp, ui.End, [4]float32{2, 3, 0, 0}},
		{"start below", GenieDown, ui.Start, [4]float32{0, 0, 2, 3}},
		{"center above", GenieUp, ui.Center, [4]float32{2, 0, 0, 0}},
		{"side unchanged", GenieLeft, ui.Start, [4]float32{0, 0, 0, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := genieMenuMarginFor(tt.direction, tt.align, 2, 3); got != tt.want {
				t.Fatalf("margin = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGenieShaderHasDirectionalGlass(t *testing.T) {
	for _, token := range []string{
		"var Direction vec2", "Direction.y < -0.5", "Direction.y > 0.5", "Direction.x < -0.5",
		"var NearClose float", "var FarClose float", "backdropSample(", "layerSample(",
	} {
		if !strings.Contains(genieSource, token) {
			t.Fatalf("genie shader is missing %q", token)
		}
	}
	for _, token := range []string{"sin(", "cos(", "rotate"} {
		if strings.Contains(genieSource, token) {
			t.Fatalf("genie shader must not rotate: found %q", token)
		}
	}
	initGenieShader()
	if genieShader == nil {
		t.Fatal("genie shader did not compile")
	}
}

// TestGeniePanelKeepsBackdropGlass 保证静止和吸入中途都不是均匀填充：
// 不同位置应透出不同背景，说明 shader 真的读取了 backdrop。
func TestGeniePanelKeepsBackdropGlass(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(24, 34, 52)).ZIndex(-1)
		ui.Box(c).Absolute().Top(40).Left(0).Size(110, 56).Background(ui.RGB(220, 64, 88)).ZIndex(-1)
		ui.Box(c).Absolute().Top(40).Left(110).Size(110, 56).Background(ui.RGB(40, 120, 160)).ZIndex(-1)
		menu := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButton(c, menu, PanelSpec(), func(m *ui.Menu) { m.Item("刷新背景") })
	}, 320, 200)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	sample := func(img *image.RGBA, x, y int) [3]uint8 {
		p := img.RGBAAt(x, y)
		return [3]uint8{p.R, p.G, p.B}
	}
	diff := func(a, b [3]uint8) int {
		total := 0
		for i := range a {
			total += int(max(a[i], b[i]) - min(a[i], b[i]))
		}
		return total
	}

	// 吸入到一半时仍然要读 backdrop：不能在这一帧换成不透明的 Lite 填充。
	tt.Advance(DefaultGenieSpec().Duration / 2)
	mid := tt.Image()
	if mid == nil {
		t.Fatal("tester produced no mid-animation image")
	}
	rawRed, rawBlue := [3]uint8{220, 64, 88}, [3]uint8{40, 120, 160}
	midRed, midBlue := sample(mid, 60, 45), sample(mid, 140, 45)
	if diff(midRed, midBlue) < 40 {
		t.Fatalf("mid-animation panel looks like a flat fill: red = %v, blue = %v", midRed, midBlue)
	}
	if diff(midRed, rawRed) < 60 || midRed == rawRed {
		t.Fatalf("mid-animation panel shows the raw backdrop instead of glass: %v", midRed)
	}

	tt.Advance(DefaultGenieSpec().Duration)
	img := tt.Image()
	if img == nil {
		t.Fatal("tester produced no image")
	}
	restRed, restBlue := sample(img, 60, 55), sample(img, 140, 55)
	if diff(restRed, restBlue) < 40 {
		t.Fatalf("panel looks like a flat fill: red = %v, blue = %v", restRed, restBlue)
	}
	if restRed == rawRed || restBlue == rawBlue {
		t.Fatalf("panel shows the raw backdrop instead of glass: red = %v, blue = %v", restRed, restBlue)
	}

	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("close menu: %v", err)
	}
	tt.Advance(DefaultGenieSpec().Duration)
}

// TestGenieWarpIsVertical 验证向上吸入是竖向收束：顶端向右已经收走，
// 靠锚点的同一行左右仍有玻璃，且下面一行已整体抬空，没有旋转或斜切。
func TestGenieWarpIsVertical(t *testing.T) {
	d := DefaultGenieSpec().Duration
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(24, 34, 52)).ZIndex(-1)
		ui.Box(c).Absolute().Top(40).Left(0).Size(110, 56).Background(ui.RGB(220, 64, 88)).ZIndex(-1)
		ui.Box(c).Absolute().Top(40).Left(110).Size(110, 56).Background(ui.RGB(40, 120, 160)).ZIndex(-1)
		menu := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButton(c, menu, PanelSpec(), func(m *ui.Menu) { m.Item("刷新背景") })
	}, 320, 200)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(d)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("close menu: %v", err)
	}
	tt.Advance(d / 2)
	tt.Advance(d / 3)
	img := tt.Image()
	if img == nil {
		t.Fatal("tester produced no late image")
	}
	at := func(x, y int) [3]uint8 {
		p := img.RGBAAt(x, y)
		return [3]uint8{p.R, p.G, p.B}
	}
	diff := func(a, b [3]uint8) int {
		total := 0
		for i := range a {
			total += int(max(a[i], b[i]) - min(a[i], b[i]))
		}
		return total
	}
	rawDark, rawRed, rawBlue := [3]uint8{24, 34, 52}, [3]uint8{220, 64, 88}, [3]uint8{40, 120, 160}

	// 面板元素从窗口边缘内缩 4 DIP，玻璃现在与面板元素重合；取点都按
	// 修正后的几何选择：远端在收束楔形之上，锚点两侧仍在玻璃内。
	topRight := at(140, 37)
	if diff(topRight, rawDark) > 12 {
		t.Fatalf("top right did not collapse into the anchor: %v, raw backdrop = %v", topRight, rawDark)
	}
	left, right := at(12, 42), at(72, 42)
	if min(diff(left, rawRed), diff(left, rawBlue)) < 60 {
		t.Fatalf("left side lost glass at the same row: %v", left)
	}
	if min(diff(right, rawRed), diff(right, rawBlue)) < 60 {
		t.Fatalf("right side lost glass at the same row: %v", right)
	}
	below := at(72, 55)
	if diff(below, rawRed) > 12 {
		t.Fatalf("panel was not lifted upward: %v, raw backdrop = %v", below, rawRed)
	}
	tt.Advance(d)
}

// TestGenieWidthShrinksFarEdge 验证吸入中段远侧也已经横向收窄，而不是
// 保持原宽整体向上平移。旧版只在 FarClose 之后才收远侧，会在这里失败。
func TestGenieWidthShrinksFarEdge(t *testing.T) {
	d := DefaultGenieSpec().Duration
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(24, 34, 52)).ZIndex(-1)
		menu := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButton(c, menu, PanelSpec(), func(m *ui.Menu) { m.Item("刷新背景") })
	}, 320, 200)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(d)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("close menu: %v", err)
	}
	tt.Advance(d/2 + d/3)
	panel, ok := tt.Find(genieMenuPanelLabel)
	if !ok {
		t.Fatal("tester did not find the menu panel")
	}
	img := tt.Image()
	bg := func(x, y int) bool {
		r, g, b, _ := img.At(x, y).RGBA()
		return r>>8 == 24 && g>>8 == 34 && b>>8 == 52
	}
	maxWidth := 0
	for y := int(panel.Y); y < int(panel.Y+panel.H); y++ {
		minX, maxX := -1, -1
		for x := int(panel.X); x < int(panel.X+panel.W); x++ {
			if !bg(x, y) {
				if minX < 0 {
					minX = x
				}
				maxX = x
			}
		}
		if minX >= 0 {
			maxWidth = max(maxWidth, maxX-minX+1)
		}
	}
	if maxWidth == 0 {
		t.Fatal("panel is not visible mid-animation")
	}
	// 新曲线在中段应明显窄于面板原宽；旧实现远侧保持 1.0，宽度接近原宽。
	if maxWidth >= int(panel.W)*2/3 {
		t.Fatalf("widest visible row = %d, want well below panel width %v", maxWidth, panel.W)
	}
}

// TestGenieMenuAttachesClose 保证主面板不再用 mygo 默认的 8 DIP 间距：
// 面板贴着按钮底边展开，菜单文字的左边缘与按钮左边缘基本对齐。
func TestGenieMenuAttachesClose(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(24, 34, 52)).ZIndex(-1)
		menu := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButton(c, menu, PanelSpec(), func(m *ui.Menu) { m.Item("刷新背景") })
	}, 320, 200)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(DefaultGenieSpec().Duration)

	button, ok := tt.Find("主菜单")
	if !ok {
		t.Fatal("tester did not find the menu button")
	}
	item, ok := tt.Find("刷新背景")
	if !ok {
		t.Fatal("tester did not find the menu item")
	}
	// 菜单文字相对面板还有约 8 DIP 的行内边距，因此允许小幅右偏。
	if item.X < button.X || item.X > button.X+12 {
		t.Fatalf("menu item left %v is not near button left %v", item.X, button.X)
	}
	// 按钮底部是 button.Y + button.H；面板再留 2 DIP 间距和少量内边距。
	bottom := button.Y + button.H
	if item.Y < bottom || item.Y > bottom+14 {
		t.Fatalf("menu item top %v is not close to button bottom %v", item.Y, bottom)
	}
}

func TestGlassMenuGenieFrames(t *testing.T) {
	d := DefaultGenieSpec().Duration
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30)).ZIndex(-1)
		menu := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButton(c, menu, PanelSpec(), func(m *ui.Menu) {
			m.Item("刷新背景")
		})
	}, 320, 200)

	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	visible := func() bool { return slices.Contains(tt.Menu(), "刷新背景") }
	if !visible() {
		t.Fatalf("menu = %v, want 刷新背景", tt.Menu())
	}
	if !tt.FramePending() {
		t.Fatal("enter animation asked for no frame")
	}
	tt.Advance(d / 2)
	if !visible() {
		t.Fatalf("menu missing halfway through enter: %v", tt.Menu())
	}
	if !tt.FramePending() {
		t.Fatal("enter animation stopped before its duration")
	}
	tt.Advance(d)
	if tt.FramePending() {
		t.Fatal("enter animation keeps asking for frames after it ends")
	}
	if !visible() {
		t.Fatalf("menu after enter = %v, want 刷新背景", tt.Menu())
	}

	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("close menu: %v", err)
	}
	if !visible() {
		t.Fatalf("menu disappeared before exit finished: %v", tt.Menu())
	}
	if !tt.FramePending() {
		t.Fatal("exit animation asked for no frame")
	}
	tt.Advance(d / 2)
	if !visible() {
		t.Fatalf("menu missing halfway through exit: %v", tt.Menu())
	}
	if !tt.FramePending() {
		t.Fatal("exit animation stopped before its duration")
	}
	tt.Advance(d)
	if tt.FramePending() {
		t.Fatal("exit animation keeps asking for frames after it ends")
	}
	if menu := tt.Menu(); len(menu) != 0 {
		t.Fatalf("menu after exit = %v, want empty", menu)
	}
}

func TestGenieDirectionVectors(t *testing.T) {
	want := map[GenieDirection][2]float32{
		GenieUp:    {0, -1},
		GenieDown:  {0, 1},
		GenieLeft:  {-1, 0},
		GenieRight: {1, 0},
	}
	for d, v := range want {
		if got := genieDirectionVector(d); got != v {
			t.Fatalf("direction %v vector = %v, want %v", d, got, v)
		}
	}
}

func TestGenieMenuOptionsDirections(t *testing.T) {
	tests := []struct {
		name      string
		direction GenieDirection
		at, self  ui.Anchor
	}{
		{"up", GenieUp, ui.AnchorBottomStart, ui.AnchorBottomStart},
		{"down", GenieDown, ui.AnchorTopStart, ui.AnchorTopStart},
		{"left", GenieLeft, ui.AnchorTopEnd, ui.AnchorTopEnd},
		{"right", GenieRight, ui.AnchorTopStart, ui.AnchorTopStart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := GenieMenuOptions(ui.Element{}, NewGenieState(), GenieMenuConfig{
				Genie: GenieSpec{Direction: tt.direction},
			})
			if opts.At != tt.at || opts.Self != tt.self {
				t.Fatalf("options anchors = (%v, %v), want (%v, %v)", opts.At, opts.Self, tt.at, tt.self)
			}
		})
	}
	// 显式覆盖对齐时，Self 跟随 At，保证 mygo 不会再叠加默认间距。
	opts := GenieMenuOptions(ui.Element{}, nil, GenieMenuConfig{
		At: ui.AnchorTopEnd, Self: ui.AnchorBottomEnd,
	})
	if opts.At != ui.AnchorTopEnd || opts.Self != ui.AnchorTopEnd {
		t.Fatalf("overridden anchors = (%v, %v), want (%v, %v)",
			opts.At, opts.Self, ui.AnchorTopEnd, ui.AnchorTopEnd)
	}
}

// TestGenieExplicitDirection 验证配置的方向真的改变面板相对按钮的位置，
// 而不只是改变 shader 参数。
func TestGenieExplicitDirection(t *testing.T) {
	const d = 80 * time.Millisecond
	tests := []struct {
		name   string
		dir    GenieDirection
		place  func(ui.Element) ui.Element
		above  bool
		below  bool
		beside int // -1 在按钮左侧，1 在右侧，0 不检查横向
	}{
		{"up", GenieUp, func(e ui.Element) ui.Element { return e.Absolute().Top(10).Left(10) }, false, true, 0},
		{"down", GenieDown, func(e ui.Element) ui.Element { return e.Absolute().Top(140).Left(10) }, true, false, 0},
		{"left", GenieLeft, func(e ui.Element) ui.Element { return e.Absolute().Top(10).Left(20) }, false, false, 1},
		{"right", GenieRight, func(e ui.Element) ui.Element { return e.Absolute().Top(10).Left(360) }, false, false, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ttest := ui.NewTester(func(c *ui.Context) {
				ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30)).ZIndex(-1)
				button := tt.place(GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start))
				GlassMenuButtonWith(c, button, GenieMenuConfig{
					Glass: PanelSpec(),
					Genie: GenieSpec{Direction: tt.dir, Duration: d},
					Build: func(m *ui.Menu) { m.Item("刷新背景") },
				})
			}, 400, 200)
			if err := ttest.Click("主菜单"); err != nil {
				t.Fatalf("open menu: %v", err)
			}
			ttest.Advance(d)
			button, ok := ttest.Find("主菜单")
			if !ok {
				t.Fatal("tester did not find the menu button")
			}
			item, ok := ttest.Find("刷新背景")
			if !ok {
				t.Fatal("tester did not find the menu item")
			}
			if tt.above && item.Y >= button.Y {
				t.Fatalf("direction %v: menu top %v is not above button %v", tt.dir, item.Y, button.Y)
			}
			if tt.below && item.Y <= button.Y+button.H {
				t.Fatalf("direction %v: menu top %v is not below button bottom %v",
					tt.dir, item.Y, button.Y+button.H)
			}
			switch tt.beside {
			case 1:
				if item.X <= button.X+button.W {
					t.Fatalf("direction %v: menu left %v is not right of button %v", tt.dir, item.X, button.X+button.W)
				}
			case -1:
				if item.X >= button.X {
					t.Fatalf("direction %v: menu left %v is not left of button %v", tt.dir, item.X, button.X)
				}
			}
			ttest.Click("主菜单")
			ttest.Advance(d)
		})
	}
}

// TestGenieCustomDuration 验证速度配置会端到端影响帧请求的生命周期。
func TestGenieCustomDuration(t *testing.T) {
	const d = 60 * time.Millisecond
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30)).ZIndex(-1)
		button := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButtonWith(c, button, GenieMenuConfig{
			Glass: PanelSpec(),
			Genie: GenieSpec{Duration: d},
			Build: func(m *ui.Menu) { m.Item("刷新背景") },
		})
	}, 320, 200)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	if !tt.FramePending() {
		t.Fatal("custom-duration enter asked for no frame")
	}
	tt.Advance(d / 2)
	if !tt.FramePending() {
		t.Fatal("custom-duration enter stopped before 60ms")
	}
	// 帧按刷新节拍推进，终点可能落在 60ms 后的第一帧，允许一次刷新误差。
	tt.Advance(d + 20*time.Millisecond)
	if tt.FramePending() {
		t.Fatal("custom-duration enter kept asking for frames past its duration")
	}
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("close menu: %v", err)
	}
	if !tt.FramePending() {
		t.Fatal("custom-duration exit asked for no frame")
	}
	tt.Advance(d + 20*time.Millisecond)
	if tt.FramePending() {
		t.Fatal("custom-duration exit kept asking for frames past its duration")
	}
}

// TestGenieGlassMatchesPanel 验证玻璃表面与面板元素边界重合。mygo 的
// LayerEffect 已经按效果区域的 inset 把坐标换算到面板盒内，shader 不能再
// 减一次 inset，否则玻璃和内容会整体右下偏移 genieLayerMargin。
func TestGenieGlassMatchesPanel(t *testing.T) {
	const d = 80 * time.Millisecond
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30)).ZIndex(-1)
		menu := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start).
			Absolute().Top(20).Left(10)
		GlassMenuButtonWith(c, menu, GenieMenuConfig{
			Glass: PanelSpec(),
			Genie: GenieSpec{Duration: d},
			Build: func(m *ui.Menu) { m.Item("刷新背景") },
		})
	}, 400, 200)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(d)
	panel, ok := tt.Find(genieMenuPanelLabel)
	if !ok {
		t.Fatal("tester did not find the menu panel")
	}
	img := tt.Image()
	bg := func(x, y int) bool {
		r, g, b, _ := img.At(x, y).RGBA()
		return r>>8 == 20 && g>>8 == 20 && b>>8 == 30
	}
	// 横向检查右边缘：若玻璃被额外平移（例如旧版多减 8 DIP inset），
	// 最后一个非背景像素会明显越过面板元素右边缘。
	row := int(panel.Y + panel.H/2)
	panelRight := int(panel.X + panel.W)
	lastX := -1
	for x := panelRight + 8; x >= panelRight-8; x-- {
		if !bg(x, row) {
			lastX = x
			break
		}
	}
	if lastX < panelRight-3 || lastX > panelRight+2 {
		t.Fatalf("glass right edge = %d, want panel right %d", lastX, panelRight)
	}
	// 顶部：取面板水平中点，避开左右边缘的抗锯齿。
	col := int(panel.X + panel.W/2)
	firstY := -1
	for y := int(panel.Y) + 2; y < int(panel.Y)+20; y++ {
		if !bg(col, y) {
			firstY = y
			break
		}
	}
	if firstY < 0 || firstY > int(panel.Y)+3 {
		t.Fatalf("glass top edge = %d, want panel top %v", firstY, panel.Y)
	}
}

// TestGenieMenuAlignmentDefaultsToStart 验证没有记录按钮对齐方式时，菜单按
// 默认的左对齐贴按钮左边。
func TestGenieMenuAlignmentDefaultsToStart(t *testing.T) {
	const d = 80 * time.Millisecond
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30)).ZIndex(-1)
		trigger := ui.ButtonBase(c).Label("主菜单").Size(28, 28).
			Absolute().Top(20).Left(10)
		GlassMenuButtonWith(c, trigger, GenieMenuConfig{
			Glass: PanelSpec(),
			Genie: GenieSpec{Duration: d},
			Build: func(m *ui.Menu) { m.Item("刷新背景") },
		})
	}, 400, 200)
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(d)
	button, ok := tt.Find("主菜单")
	if !ok {
		t.Fatal("tester did not find the menu button")
	}
	panel, ok := tt.Find(genieMenuPanelLabel)
	if !ok {
		t.Fatal("tester did not find the menu panel")
	}
	if d := max(panel.X, button.X) - min(panel.X, button.X); d > 1 {
		t.Fatalf("default panel left %v is not at button left %v", panel.X, button.X)
	}
}

// TestGenieMenuAlignment 验证菜单面板边缘对齐按钮的可点击区域（按钮盒）：
// 左对齐贴按钮左边，右对齐贴按钮右边；左侧放不下时 mygo 的 AttachTo 会翻到
// 另一侧。
func TestGenieMenuAlignment(t *testing.T) {
	const (
		d         = 80 * time.Millisecond
		longLabel = "一个特别长的菜单项用来测量面板宽度"
	)
	distance := func(a, b float32) float32 { return max(a, b) - min(a, b) }
	openAt := func(t *testing.T, align ui.Align, x float32) (button, panel ui.Rect) {
		t.Helper()
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30)).ZIndex(-1)
			trigger := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", align).
				Absolute().Top(20).Left(x)
			// 不显式传 Align，验证菜单自动跟随按钮自身的对齐。
			GlassMenuButtonWith(c, trigger, GenieMenuConfig{
				Glass: PanelSpec(),
				Genie: GenieSpec{Duration: d},
				Build: func(m *ui.Menu) {
					m.Item("刷新背景")
					m.Item(longLabel)
				},
			})
		}, 400, 200)
		if err := tt.Click("主菜单"); err != nil {
			t.Fatalf("open menu: %v", err)
		}
		tt.Advance(d)
		var ok bool
		button, ok = tt.Find("主菜单")
		if !ok {
			t.Fatal("tester did not find the menu button")
		}
		panel, ok = tt.Find(genieMenuPanelLabel)
		if !ok {
			t.Fatal("tester did not find the menu panel")
		}
		tt.Click("主菜单")
		tt.Advance(d)
		return
	}

	// 左对齐：面板边框贴按钮左边。
	button, panel := openAt(t, ui.Start, 10)
	if d := distance(panel.X, button.X); d > 1 {
		t.Fatalf("left-aligned panel left %v is not at button left %v", panel.X, button.X)
	}

	// 右对齐：面板边框贴按钮右边。
	button, panel = openAt(t, ui.End, 360)
	panelRight, buttonRight := panel.X+panel.W, button.X+button.W
	if d := distance(panelRight, buttonRight); d > 1 {
		t.Fatalf("right-aligned panel right %v is not at button right %v", panelRight, buttonRight)
	}

	// 左对齐但右侧空间不足：应自动退化为贴按钮右边的翻转布局。
	button, panel = openAt(t, ui.Start, 360)
	panelRight, buttonRight = panel.X+panel.W, button.X+button.W
	if d := distance(panelRight, buttonRight); d > 1 {
		t.Fatalf("fallback panel right %v is not at button right %v", panelRight, buttonRight)
	}

	// 居中：面板中心对齐按钮中心。
	button, panel = openAt(t, ui.Center, 180)
	panelCenter, buttonCenter := panel.X+panel.W/2, button.X+button.W/2
	if d := distance(panelCenter, buttonCenter); d > 1 {
		t.Fatalf("centered panel center %v is not at button center %v", panelCenter, buttonCenter)
	}
}

// TestGenieCloseKeepsPanelOnFirstFrame 验证点击按钮收起期间面板始终在：
// mygo 会在构建帧时因按钮再次按下移除菜单，若关闭意图等到回写 Open 后才记录，
// 面板会空一帧再画回来，表现为收起前闪一下。
func TestGenieCloseKeepsPanelOnFirstFrame(t *testing.T) {
	d := DefaultGenieSpec().Duration
	var tt *ui.Tester
	var panelHistory []bool
	tt = ui.NewTester(func(c *ui.Context) {
		// Tester.Click 内部的 settle 会连续跑完点击触发的多帧，只查最后一帧
		// 会漏掉中间的空白帧；这里在每次构建时记录上一帧的面板状态。
		if tt != nil {
			_, shown := tt.Find(genieMenuPanelLabel)
			panelHistory = append(panelHistory, shown)
		}
		ui.Box(c).Absolute().Fill().Background(ui.RGB(20, 20, 30)).ZIndex(-1)
		trigger := GlassIconButton(c, testMenuIcon(), 24, "主菜单", "主菜单", ui.Start)
		GlassMenuButton(c, trigger, PanelSpec(), func(m *ui.Menu) { m.Item("刷新背景") })
	}, 320, 200)

	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("open menu: %v", err)
	}
	tt.Advance(d)
	if _, ok := tt.Find(genieMenuPanelLabel); !ok {
		t.Fatal("menu panel was not drawn after opening")
	}

	panelHistory = nil
	if err := tt.Click("主菜单"); err != nil {
		t.Fatalf("close menu: %v", err)
	}
	if len(panelHistory) == 0 {
		t.Fatal("close click did not build a frame")
	}
	for i, shown := range panelHistory {
		if !shown {
			t.Fatalf("menu panel disappeared on close-build %d", i)
		}
	}

	tt.Advance(d + 50*time.Millisecond)
	if _, ok := tt.Find(genieMenuPanelLabel); ok {
		t.Fatal("menu panel is still drawn after the inhale finished")
	}
}
