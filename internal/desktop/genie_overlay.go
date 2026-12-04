package desktop

import (
	"time"

	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// genieWatchdog 是一轮动画的兜底时限：窗口被别的原因藏掉、帧不再来时，
// 超时也要收尾，否则待办（把真实窗口恢复出来）会永远不执行。
const genieWatchdog = 2 * time.Second

// GenieOverlay 是播放窗口快照「魔法吸入」的独立悬浮窗。
// 它平时隐藏，只在 Dock 触发最小化/恢复时盖到目标窗口上播一段形变，
// 播完立刻隐藏；同一时间只播一轮，新一轮会先补做上一轮的收尾。
type GenieOverlay struct {
	win  *mygo.Window
	view *desktopui.GenieOverlayView
	// below 是动画窗要压在它下面的窗口（Dock）：目标窗口常常盖住 Dock
	// 所在的屏幕底部，动画窗若在 Dock 之上，画面会把收束点一起遮住。
	below *mygo.Window

	// gen 是播放代数：每开一轮加一，用来作废上一轮还没跑完的收尾回调。
	gen int
	// pending 是本轮结束时要做的收尾（恢复窗口等），被新一轮顶掉时立刻补做。
	pending func()
}

// NewGenieOverlay 创建常驻隐藏的动画窗口。below 是 Dock 窗口。
// 不设 DisableMove：mygo 会给不可移动的窗口强制 SWP_NOMOVE，
// 而这个窗口每轮都要挪到目标窗口的位置上。
func NewGenieOverlay(below *mygo.Window) *GenieOverlay {
	view := &desktopui.GenieOverlayView{}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:   "Gesktop Genie",
		Content: ui.View(view.Render),

		Frameless: true,
		Hidden:    true,
		Width:     480,
		Height:    320,

		Panel:        true,
		DisableFocus: true,
		AlwaysOnTop:  true,
		SkipTaskbar:  true,

		Transparent:     true,
		BackgroundColor: "#00000000",

		DisableResize:   true,
		DisableMinimize: true,
		DisableMaximize: true,
		DisableClose:    true,
		DisableShadow:   true,
	})
	prepareDockWindow(win)
	win.Hide()
	return &GenieOverlay{win: win, view: view, below: below}
}

// GeniePlay 描述一轮动画：快照、目标窗口矩形与收束点。
type GeniePlay struct {
	Snapshot *ui.Bitmap
	// Rect 是目标窗口的屏幕矩形，单位物理像素；动画窗口就盖在它上面。
	Rect Rect
	// Scale 是该矩形的物理像素每 DIP 数，用来把 DIP 的锚点和窗口尺寸
	// 放到同一套单位里比较。
	Scale float64
	// AnchorX/AnchorY 是收束点在动画窗口内的 DIP 坐标，
	// 由调用方按窗口矩形换算好；Play 会再夹进窗口范围。
	AnchorX, AnchorY float32
	// Forward 为 true 播吸入（0→1，最小化），false 播倒放（1→0，恢复）。
	Forward bool
	// OnDone 在形变到点、真实窗口就位之后调用一次。
	OnDone func()
}

// Play 在目标窗口上播一轮动画。任何一步不成立都会立刻执行待办并回调
// OnDone，保证调用方不会因为动画缺条件而卡住（例如窗口永远不恢复）。
func (g *GenieOverlay) Play(p GeniePlay) {
	if g == nil {
		if p.OnDone != nil {
			p.OnDone()
		}
		return
	}
	// 先把上一轮没做完的收尾补上：它可能正等着把窗口恢复出来。
	g.finishPending()
	g.gen++
	gen := g.gen

	scale := p.Scale
	if scale <= 0 {
		scale = 1
	}
	width := float32(float64(p.Rect.Width()) / scale)
	height := float32(float64(p.Rect.Height()) / scale)
	if p.Snapshot == nil || width <= 0 || height <= 0 {
		if p.OnDone != nil {
			p.OnDone()
		}
		return
	}
	g.pending = p.OnDone

	// 收束点夹进窗口：形变带滑出窗口会让画面提前消失，
	// 于是动画后半段只剩空白。
	anchorX := min(max(p.AnchorX, 0), width)
	anchorY := min(max(p.AnchorY, 0), height)
	if anchorX == 0 && anchorY == 0 {
		// GenieSpec.normalized() 会把 (0,0) 当成没设锚点换成默认值，
		// 稍微挪开一点，保证收束点就是 Dock 图标。
		anchorY = 0.01
	}

	g.view.Begin(p.Snapshot, anchorX, anchorY, p.Forward, func() {
		g.done(gen)
	})
	placeGenie(g.win, p.Rect, g.belowHwnd())
	g.win.ShowInactive()
	g.win.Invalidate()

	// 兜底：帧不来时也要收尾，否则真实窗口会一直留在最小化状态。
	go func() {
		time.Sleep(genieWatchdog)
		mygo.RunOnMain(func() {
			if gen == g.gen {
				g.done(gen)
			}
		})
	}()
}

// done 在形变到点后收尾：先执行待办（恢复真实窗口），再隐藏动画窗口。
// 顺序不能反，否则会先露出一帧桌面。回调来自渲染过程中，
// 推迟到下一拍再动窗口。
func (g *GenieOverlay) done(gen int) {
	go func() {
		time.Sleep(10 * time.Millisecond)
		mygo.RunOnMain(func() {
			if gen != g.gen {
				return
			}
			g.gen++ // 先作废自己，避免 watchdog 再收一次尾
			g.finishPending()
			g.win.Hide()
		})
	}()
}

// finishPending 执行并清掉待办，可重复调用。
func (g *GenieOverlay) finishPending() {
	fn := g.pending
	g.pending = nil
	if fn != nil {
		fn()
	}
}

// Stop 立刻收掉动画窗口；退出时调用。
func (g *GenieOverlay) Stop() {
	if g == nil {
		return
	}
	g.gen++
	g.finishPending()
	g.win.Hide()
}

// belowHwnd 返回动画窗要压在下面的窗口句柄；Dock 没句柄时退回 topmost。
func (g *GenieOverlay) belowHwnd() uintptr {
	if g.below != nil {
		if h := g.below.NativeHandle(); h != 0 {
			return h
		}
	}
	return hwndTopmost
}

// placeGenie 把动画窗口挪到目标窗口的矩形上（物理像素），不抢焦点。
// below 决定它在 Z 序里排在谁下面。
func placeGenie(win *mygo.Window, r Rect, below uintptr) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		setWindowPos(hwnd, below,
			r.Left, r.Top, r.Width(), r.Height(),
			swpNoActivate)
	})
}
