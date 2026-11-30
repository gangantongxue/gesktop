//go:build windows

package desktop

import (
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
)

const (
	appBarSubclassID = 0x47454252 // "GEBR"

	abnStateChange   = 0
	abnFullscreenApp = 1
	abnPosChanged    = 2
	abnWindowArrange = 3

	hotkeyID = 1
)

// AppBarCallbacks 是顶栏与主流程、策略引擎之间的回调。
// 所有回调都在主线程执行。
type AppBarCallbacks struct {
	// OnHide 在顶栏即将隐藏前调用，用于关闭菜单 flyout。
	OnHide func()
	// OnScreenChanged 在显示器/DPI 变化后调用，让顶栏视图更新壁纸裁剪尺寸。
	OnScreenChanged func(Monitor)
	// OnShown 在顶栏每次显示并完成 AppBar 定位后调用，用于 SPI fallback 预留顶部工作区。
	OnShown func(Rect)
	// OnFullscreen 对应 AppBar 的 ABN_FULLSCREENAPP，通知策略引擎尽快重新评估。
	OnFullscreen func()
	// OnHotkey 对应 Ctrl+Alt+B，用于手动切换顶栏显示。
	OnHotkey func()
}

type appBarEvent uint8

const (
	appBarEventTaskbarCreated appBarEvent = iota
	appBarEventPosChanged
	appBarEventStateChange
	appBarEventFullscreen
	appBarEventDisplayChange
	appBarEventDPIChanged
	appBarEventHotkey
)

// BarAppBar 管理顶栏窗口的 AppBar 注册、子类化消息与显示状态。
type BarAppBar struct {
	win *mygo.Window
	cb  AppBarCallbacks

	hwnd        uintptr
	callbackMsg uint32
	taskbarMsg  uint32
	monitor     Monitor
	heightPx    int32
	rc          rect
	registered  bool
	subclassed  bool
	hotkey      bool
	started     bool
	visible     atomic.Bool
	events      chan appBarEvent
	done        chan struct{}
	loopDone    chan struct{}
	closeOnce   sync.Once
}

// NewBarAppBar 创建顶栏 AppBar 控制器。窗口必须已经创建但可以保持隐藏。
func NewBarAppBar(win *mygo.Window, cb AppBarCallbacks) *BarAppBar {
	return &BarAppBar{
		win:      win,
		cb:       cb,
		events:   make(chan appBarEvent, 32),
		done:     make(chan struct{}),
		loopDone: make(chan struct{}),
	}
}

// Start 注册子类化、热键和 AppBar，并显示顶栏。
// 所有调用都在主线程执行。
func (a *BarAppBar) Start() error {
	if a.started {
		return nil
	}
	if a.win == nil {
		return fmt.Errorf("nil bar window")
	}
	hwnd := a.win.NativeHandle()
	if hwnd == 0 {
		return fmt.Errorf("bar window has no native handle")
	}
	a.hwnd = hwnd
	a.callbackMsg, a.taskbarMsg = appBarMessages()

	registerSubclassTarget(hwnd, a)
	ret, _, callErr := procSetWindowSubclass.Call(hwnd, appBarSubclass(), appBarSubclassID, 0)
	if ret == 0 {
		unregisterSubclassTarget(hwnd)
		slog.Warn("install app bar window subclass", "err", callErr)
	} else {
		a.subclassed = true
	}
	if a.callbackMsg == 0 {
		slog.Warn("register AppBar callback message failed")
	}

	// Ctrl+Alt+B 是策略误判时的逃生口；注册失败不阻止顶栏工作。
	ret, _, callErr = procRegisterHotKey.Call(hwnd, hotkeyID, modControl|modAlt|modNoRepeat, vkB)
	if ret == 0 {
		slog.Warn("register top bar hotkey Ctrl+Alt+B", "err", callErr)
	} else {
		a.hotkey = true
	}

	a.started = true
	go a.eventLoop()
	if err := a.Show(); err != nil {
		return err
	}
	return nil
}

// Stop 注销热键、AppBar 和子类化；可重复调用，所有调用都在主线程执行。
func (a *BarAppBar) Stop() {
	if a == nil || !a.started {
		return
	}
	a.closeOnce.Do(func() { close(a.done) })
	if a.hotkey {
		procUnregisterHotKey.Call(a.hwnd, hotkeyID)
		a.hotkey = false
	}
	a.unregisterAppBar()
	a.win.SetAlwaysOnTop(false)
	if a.subclassed {
		procRemoveWindowSubclass.Call(a.hwnd, appBarSubclass(), appBarSubclassID)
		a.subclassed = false
	}
	unregisterSubclassTarget(a.hwnd)
	a.started = false
	a.visible.Store(false)
}

// Show 显示顶栏；如果 AppBar 尚未注册则重新注册。所有调用都在主线程执行。
func (a *BarAppBar) Show() error {
	if a == nil || a.win == nil || a.hwnd == 0 {
		return fmt.Errorf("bar window is not ready")
	}
	a.updateMonitor()
	if !a.registered {
		a.registerAppBar()
	} else {
		a.setAppBarPosition()
	}
	a.win.SetAlwaysOnTop(true)
	a.placeWindow()
	a.win.ShowInactive()
	a.visible.Store(true)
	a.notifyScreen()
	a.notifyShown()
	a.verifyWorkArea()
	a.verifyWindowBounds()
	return nil
}

// Hide 隐藏顶栏、取消 topmost 并注销 AppBar。所有调用都在主线程执行。
func (a *BarAppBar) Hide() {
	if a == nil || a.win == nil {
		return
	}
	if !a.visible.Load() {
		return
	}
	if a.cb.OnHide != nil {
		a.cb.OnHide()
	}
	a.win.Hide()
	a.win.SetAlwaysOnTop(false)
	a.unregisterAppBar()
	a.visible.Store(false)
}

// Visible 报告顶栏当前是否显示；可跨 goroutine 读取。
func (a *BarAppBar) Visible() bool {
	return a != nil && a.visible.Load()
}

func (a *BarAppBar) eventLoop() {
	defer close(a.loopDone)
	for {
		select {
		case ev := <-a.events:
			mygo.RunOnMain(func() { a.handleEvent(ev) })
		case <-a.done:
			return
		}
	}
}

func (a *BarAppBar) handleEvent(ev appBarEvent) {
	if !a.started {
		return
	}
	switch ev {
	case appBarEventTaskbarCreated:
		// Explorer 重启后旧注册已丢失；隐藏状态保持，等游戏退出再注册。
		a.registered = false
		if a.visible.Load() {
			if err := a.Show(); err != nil {
				slog.Warn("re-register app bar after TaskbarCreated", "err", err)
			}
		}
	case appBarEventPosChanged:
		if a.visible.Load() {
			a.relayout()
		}
	case appBarEventStateChange:
		if a.visible.Load() {
			a.win.SetAlwaysOnTop(true)
			a.placeWindow()
		}
	case appBarEventFullscreen:
		if a.cb.OnFullscreen != nil {
			a.cb.OnFullscreen()
		}
	case appBarEventDisplayChange, appBarEventDPIChanged:
		a.relayout()
	case appBarEventHotkey:
		if a.cb.OnHotkey != nil {
			a.cb.OnHotkey()
		}
	}
}

func (a *BarAppBar) relayout() {
	a.updateMonitor()
	if a.visible.Load() {
		if !a.registered {
			a.registerAppBar()
		} else {
			a.setAppBarPosition()
		}
		a.win.SetAlwaysOnTop(true)
		a.placeWindow()
		a.notifyShown()
		a.verifyWorkArea()
		a.verifyWindowBounds()
	}
	a.notifyScreen()
}

func (a *BarAppBar) updateMonitor() {
	mon, err := PrimaryMonitor()
	if err != nil {
		slog.Warn("resolve primary monitor for top bar", "err", err)
		return
	}
	a.monitor = mon
	a.heightPx = barHeightPx(mon.DPI)
	a.rc = rect{
		Left:   mon.Monitor.Left,
		Top:    mon.Monitor.Top,
		Right:  mon.Monitor.Right,
		Bottom: mon.Monitor.Top + a.heightPx,
	}
}

func (a *BarAppBar) registerAppBar() {
	if a.heightPx == 0 {
		a.updateMonitor()
	}
	abd := appBarData{
		Size:        uint32(unsafe.Sizeof(appBarData{})),
		Hwnd:        a.hwnd,
		CallbackMsg: a.callbackMsg,
		Edge:        abeTop,
		RC:          a.rc,
	}
	ret, _, callErr := procSHAppBarMessage.Call(abmNew, uintptr(unsafe.Pointer(&abd)))
	if ret == 0 {
		slog.Warn("ABM_NEW failed; top bar will still stay above normal windows", "err", callErr)
	} else {
		a.registered = true
	}
	abd.RC = a.rc
	ret, _, callErr = procSHAppBarMessage.Call(abmQueryPos, uintptr(unsafe.Pointer(&abd)))
	if ret == 0 {
		slog.Warn("ABM_QUERYPOS failed", "err", callErr)
	}
	abd.RC.Bottom = abd.RC.Top + a.heightPx
	ret, _, callErr = procSHAppBarMessage.Call(abmSetPos, uintptr(unsafe.Pointer(&abd)))
	if ret == 0 {
		slog.Warn("ABM_SETPOS failed", "err", callErr)
	}
	a.rc = abd.RC
}

func (a *BarAppBar) setAppBarPosition() {
	abd := appBarData{
		Size: uint32(unsafe.Sizeof(appBarData{})),
		Hwnd: a.hwnd,
		Edge: abeTop,
		RC:   a.rc,
	}
	ret, _, callErr := procSHAppBarMessage.Call(abmQueryPos, uintptr(unsafe.Pointer(&abd)))
	if ret == 0 {
		slog.Warn("ABM_QUERYPOS failed", "err", callErr)
	}
	abd.RC.Bottom = abd.RC.Top + a.heightPx
	ret, _, callErr = procSHAppBarMessage.Call(abmSetPos, uintptr(unsafe.Pointer(&abd)))
	if ret == 0 {
		slog.Warn("ABM_SETPOS failed", "err", callErr)
	}
	a.rc = abd.RC
}

func (a *BarAppBar) unregisterAppBar() {
	if !a.registered {
		return
	}
	abd := appBarData{
		Size: uint32(unsafe.Sizeof(appBarData{})),
		Hwnd: a.hwnd,
	}
	procSHAppBarMessage.Call(abmRemove, uintptr(unsafe.Pointer(&abd)))
	a.registered = false
}

func (a *BarAppBar) placeWindow() {
	setWindowPos(
		a.hwnd,
		hwndTopmost,
		a.rc.Left,
		a.rc.Top,
		a.rc.Right-a.rc.Left,
		a.rc.Bottom-a.rc.Top,
		swpNoActivate|swpShowWindow,
	)
}

func (a *BarAppBar) verifyWorkArea() {
	info := monitorForWindow(a.hwnd)
	if info.Monitor.Right <= info.Monitor.Left {
		return
	}
	wantBottom := info.Monitor.Bottom
	if info.Work.Top != a.rc.Bottom || info.Work.Bottom != wantBottom {
		slog.Warn("top bar work area verification failed",
			"work", rectFromNative(info.Work).String(),
			"monitor", rectFromNative(info.Monitor).String(),
			"bar", rectFromNative(a.rc).String(),
		)
	}
}

func (a *BarAppBar) verifyWindowBounds() {
	got := windowRect(a.hwnd)
	if got != a.rc {
		slog.Warn("top bar window bounds mismatch",
			"want", rectFromNative(a.rc).String(),
			"got", rectFromNative(got).String(),
		)
	}
}

func (a *BarAppBar) notifyScreen() {
	if a.cb.OnScreenChanged != nil {
		a.cb.OnScreenChanged(a.monitor)
	}
}

func (a *BarAppBar) notifyShown() {
	if a.cb.OnShown != nil {
		a.cb.OnShown(rectFromNative(a.rc))
	}
}

func (a *BarAppBar) receive(message uint32, wParam, lParam uintptr) {
	switch {
	case a.callbackMsg != 0 && message == a.callbackMsg:
		switch uint32(lParam) & 0xFFFF {
		case abnStateChange:
			a.post(appBarEventStateChange)
		case abnFullscreenApp:
			a.post(appBarEventFullscreen)
		case abnPosChanged:
			a.post(appBarEventPosChanged)
		case abnWindowArrange:
			a.post(appBarEventPosChanged)
		}
	case a.taskbarMsg != 0 && message == a.taskbarMsg:
		a.post(appBarEventTaskbarCreated)
	case message == wmDisplayChange:
		a.post(appBarEventDisplayChange)
	case message == wmDpiChanged:
		a.post(appBarEventDPIChanged)
	case message == wmHotkey && wParam == hotkeyID:
		a.post(appBarEventHotkey)
	}
}

func (a *BarAppBar) post(ev appBarEvent) {
	select {
	case a.events <- ev:
	default:
		// 事件风暴时合并，主线程下一次处理会重新布局/评估。
	}
}

var (
	appBarMessagesOnce sync.Once
	appBarCallbackMsg  uint32
	appBarTaskbarMsg   uint32
	appBarSubclassOnce sync.Once
	appBarSubclassPtr  uintptr
)

func appBarMessages() (uint32, uint32) {
	appBarMessagesOnce.Do(func() {
		appBarCallbackMsg = registerWindowMessage("GesktopAppBar")
		appBarTaskbarMsg = registerWindowMessage("TaskbarCreated")
	})
	return appBarCallbackMsg, appBarTaskbarMsg
}

func registerWindowMessage(name string) uint32 {
	ptr := windows.StringToUTF16Ptr(name)
	ret, _, callErr := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(ptr)))
	if ret == 0 {
		slog.Warn("RegisterWindowMessageW failed", "name", name, "err", callErr)
	}
	return uint32(ret)
}

func appBarSubclass() uintptr {
	appBarSubclassOnce.Do(func() {
		appBarSubclassPtr = windows.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam, idSubclass, refData uintptr) uintptr {
			if target, ok := lookupSubclassTarget(hwnd); ok {
				target.receive(message, wParam, lParam)
			}
			if message == wmNCDestroy {
				procRemoveWindowSubclass.Call(hwnd, appBarSubclassPtr, idSubclass)
				unregisterSubclassTarget(hwnd)
			}
			ret, _, _ := procDefSubclassProc.Call(hwnd, uintptr(message), wParam, lParam)
			return ret
		})
	})
	return appBarSubclassPtr
}
