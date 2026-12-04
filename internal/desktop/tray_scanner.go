package desktop

import (
	"log/slog"
	"sync/atomic"
	"time"

	"gesktop/internal/tray"
	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
)

// trayScanInterval 是重扫托盘注册表的间隔：图标随应用启停变化，
// 3 秒足够跟手，也不会一直读注册表和进程表。
const trayScanInterval = 3 * time.Second

// TrayScanner 定期读取托盘图标并推给顶栏视图。
// 注册表与进程表在后台线程读，解码和写视图回到主线程。
type TrayScanner struct {
	view     *desktopui.BarView
	win      *mygo.Window
	onChange func()
	stopCh   chan struct{}
	stopped  atomic.Bool
}

// NewTrayScanner 创建扫描器；onChange 在每次图标列表更新后调用，
// 用来让已打开的扩展托盘弹层同步刷新。
func NewTrayScanner(view *desktopui.BarView, win *mygo.Window, onChange func()) *TrayScanner {
	return &TrayScanner{view: view, win: win, onChange: onChange, stopCh: make(chan struct{})}
}

// Start 先同步扫一次，再按间隔重扫。
// 第一次同步做，是因为这时事件循环可能还没转起来，投递会丢。
func (s *TrayScanner) Start() {
	if s == nil || s.stopped.Load() {
		return
	}
	items, err := tray.List()
	if err != nil {
		slog.Warn("scan tray icons", "err", err)
	} else {
		s.apply(items)
	}
	go s.loop()
}

// Stop 停止扫描；退出时调用，可重复。
func (s *TrayScanner) Stop() {
	if s == nil || s.stopped.Swap(true) {
		return
	}
	close(s.stopCh)
}

func (s *TrayScanner) loop() {
	ticker := time.NewTicker(trayScanInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
		}
		if s.stopped.Load() {
			return
		}
		items, err := tray.List()
		if err != nil {
			slog.Warn("scan tray icons", "err", err)
			continue
		}
		mygo.RunOnMain(func() {
			if s.stopped.Load() {
				return
			}
			s.apply(items)
		})
	}
}

// apply 在主线程解码图标并写进视图，然后让顶栏重绘。
func (s *TrayScanner) apply(items []tray.Item) {
	tray.Decode(items)
	s.view.TrayItems = items
	if s.win != nil {
		s.win.Invalidate()
	}
	if s.onChange != nil {
		s.onChange()
	}
}
