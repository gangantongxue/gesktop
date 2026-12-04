package desktopui

import (
	"time"

	"gesktop/internal/ui/components"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const (
	// genieDuration 是一次窗口吸入/倒放的时长。
	genieDuration = 300 * time.Millisecond
	// genieRadiusDIP 是快照四角的收束圆角；Windows 11 窗口是 8 DIP。
	// 快照本身带着被截到的旧背景角，圆角把它切掉。
	genieRadiusDIP = 8
)

// GenieOverlayView 用一张窗口快照播放「魔法吸入」：Forward 为 true 时
// 把画面收进锚点（最小化），false 时从锚点倒放出来（恢复）。
// 快照与锚点由控制器在每轮播放前用 Begin 写入。
type GenieOverlayView struct {
	Snapshot *ui.Bitmap
	// AnchorX/AnchorY 是收束点在本窗口内的 DIP 坐标。控制器已把它夹进窗口，
	// 否则形变带会滑出窗口让画面提前消失。
	AnchorX, AnchorY float32
	// Forward 决定播放方向：true 为 0→1 吸入，false 为 1→0 倒放。
	Forward bool
	// OnDone 在形变到点后调用一次，由控制器隐藏窗口并推进后续动作。
	OnDone func()

	state   *components.GenieState
	started bool
	done    bool
}

// Begin 载入一轮新的播放；必须在窗口显示前调用，让第一帧就从起点开始。
func (v *GenieOverlayView) Begin(snap *ui.Bitmap, anchorX, anchorY float32, forward bool, onDone func()) {
	v.Snapshot = snap
	v.AnchorX, v.AnchorY = anchorX, anchorY
	v.Forward = forward
	v.OnDone = onDone
	v.started, v.done = false, false
}

// Render 画出快照并推进一次性形变。
func (v *GenieOverlayView) Render(c *ui.Context) {
	c.Root().Background(ui.Transparent)
	if v.Snapshot == nil {
		return
	}
	if v.state == nil {
		v.state = components.NewGenieState()
		// 玻璃只要圆角：快照是不透明位图，backdrop 采样用不上，
		// 但 Clear 档把模糊半径压到 1，省掉整屏 backdrop 捕获。
		v.state.SetGlass(components.Spec{Style: glass.Clear, Radius: genieRadiusDIP})
	}

	spec := components.GenieSpec{
		Duration:  genieDuration,
		Direction: components.GenieDown,
		AnchorX:   v.AnchorX,
		AnchorY:   v.AnchorY,
	}
	box := ui.Box(c).Key("genie-overlay-box").Fill()
	box.Children(func() {
		ui.Image(c, v.Snapshot).Fill().Fit(ui.FillBox)
	})
	components.Genie(box, v.state, spec)

	if !v.started {
		v.started = true
		from, to := float32(0), float32(1)
		if !v.Forward {
			from, to = 1, 0
		}
		v.state.StartOnce(box, from, to)
	}
	if _, arrived := v.state.StepOnce(box, spec); arrived && !v.done {
		v.done = true
		if v.OnDone != nil {
			v.OnDone()
		}
	}
}
