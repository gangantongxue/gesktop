package desktop

import (
	"log/slog"
	"time"

	"gesktop/internal/notify"
	"gesktop/internal/system"
	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	// toastCardTTL 是右上角通知卡片自动关闭前的展示时长。
	toastCardTTL = 5 * time.Second
	// toastSlideW 既是卡片宽度，也是滑入/滑出的位移距离：
	// 窗口右缘贴屏幕右缘，内容平移到窗口外即完全离开屏幕。
	toastSlideW = 340
)

// toastSlideAnim 是卡片水平平移的弹簧动画。
var toastSlideAnim = ui.Animation{
	Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0},
}

// ToastPresenter 在屏幕右上角逐条展示新通知卡片：从屏幕右侧滑入，
// 几秒后或点击后向右滑出；不抢键盘焦点，点击内容跳转源应用。
// 与 PopupManager 独立，可与顶栏弹层同时存在。
// 除 enqueue 由 RunOnMain 进入外，字段只在主线程读写。
type ToastPresenter struct {
	parent           *mygo.Window
	screenW, screenH float32
	queue            []notify.Item
	current          *mygo.Window
	timer            *time.Timer
	unsub            func()
	// seeded 保证每张卡片只在首帧把滑动量跳到屏幕外；
	// closing/closeScheduled 驱动滑出动画与动画结束后的真正关闭。
	seeded, closing, closeScheduled bool
}

// NewToastPresenter 创建 presenter；screenW/H 是屏幕 DIP 尺寸，用于右上角锚点。
func NewToastPresenter(parent *mygo.Window, screenW, screenH float32) *ToastPresenter {
	return &ToastPresenter{parent: parent, screenW: screenW, screenH: screenH}
}

// Start 启动系统通知监听（幂等）并订阅新通知。
func (p *ToastPresenter) Start() {
	notify.Default.Start()
	p.unsub = notify.Default.SubscribeAdded(func(item notify.Item) {
		// 回调来自平台轮询线程，切回主线程入队。
		mygo.RunOnMain(func() { p.enqueue(item) })
	})
}

// Stop 取消订阅并立即关闭当前卡片（退出流程不播滑出动画）。
func (p *ToastPresenter) Stop() {
	if p.unsub != nil {
		p.unsub()
		p.unsub = nil
	}
	p.queue = nil
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	if p.current != nil {
		p.current.Close()
	}
}

// SetScreenSize 更新屏幕尺寸；已展示的卡片不挪动，下一张按新尺寸定位。
func (p *ToastPresenter) SetScreenSize(w, h float32) {
	p.screenW, p.screenH = w, h
}

func (p *ToastPresenter) enqueue(item notify.Item) {
	if p.current != nil {
		p.queue = append(p.queue, item)
		return
	}
	p.show(item)
}

// show 打开一张卡片。锚点放在顶栏下沿的右上角，PlacementBottomEnd
// 让卡片挂在锚点下方、右缘贴屏幕右缘。
func (p *ToastPresenter) show(item notify.Item) {
	p.seeded, p.closing, p.closeScheduled = false, false, false
	anchor := mygo.Rectangle{
		X: int(p.screenW) - toastSlideW, Y: desktopui.BarHeightDIP + 2,
		Width: toastSlideW, Height: 1,
	}
	fly := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:     p.parent,
		Anchor:     anchor,
		Placement:  mygo.PlacementBottomEnd,
		Gap:        6,
		Width:      toastSlideW,
		FitContent: true,
		MinWidth:   toastSlideW,
		MaxWidth:   toastSlideW,
		MinHeight:  1,
		Focusable:  false, // 不抢键盘；鼠标交互不受影响
		// 不用系统阴影：它跟随窗口矩形，滑动时会留下一个空框；
		// 圆角与无边框由 prepareMenuWindow 的 DWM 属性提供。
		Shadow: false,
		Hidden: true,
		Content: ui.View(func(c *ui.Context) {
			layer := ui.Box(c).Fill()
			if !p.seeded {
				p.seeded = true
				layer.Jump("slide", toastSlideW) // 首帧从屏幕外开始
			}
			target := float32(0)
			if p.closing {
				target = toastSlideW
			}
			slide := layer.AnimateTo("slide", target, toastSlideAnim)
			layer.Translate(slide, 0)
			if p.closing && slide >= toastSlideW-1 {
				p.scheduleClose()
			}
			layer.Children(func() {
				desktopui.BuildToastCard(item, func() {
					if item.AppID != "" {
						if err := system.LaunchApp(item.AppID); err != nil {
							slog.Warn("launch notification source", "err", err, "app", item.AppID)
						}
					}
					p.requestClose()
				}, func() { p.requestClose() })(c)
			})
		}),
	})
	prepareMenuWindow(fly)
	fly.SetAlwaysOnTop(true)
	fly.Show()
	p.current = fly
	p.timer = time.AfterFunc(toastCardTTL, func() {
		mygo.RunOnMain(func() { p.requestClose() })
	})
	fly.OnClosed(func() {
		if p.current != fly {
			return
		}
		p.current = nil
		p.seeded, p.closing, p.closeScheduled = false, false, false
		if p.timer != nil {
			p.timer.Stop()
			p.timer = nil
		}
		p.showNext()
	})
}

// requestClose 播放滑出动画，动画到位后再真正关闭窗口。
func (p *ToastPresenter) requestClose() {
	if p.current == nil || p.closing {
		return
	}
	p.closing = true
	p.current.Invalidate()
}

// scheduleClose 在滑出动画完成后关闭窗口；延迟一帧，
// 避免在 build 过程中直接关窗。
func (p *ToastPresenter) scheduleClose() {
	if p.closeScheduled || p.current == nil {
		return
	}
	p.closeScheduled = true
	time.AfterFunc(10*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if p.current != nil {
				p.current.Close()
			}
		})
	})
}

// showNext 展示队列中的下一张卡片。
func (p *ToastPresenter) showNext() {
	if len(p.queue) == 0 {
		return
	}
	item := p.queue[0]
	p.queue = p.queue[1:]
	p.show(item)
}
