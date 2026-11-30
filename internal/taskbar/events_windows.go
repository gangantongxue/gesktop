//go:build windows

package taskbar

import (
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	taskbarGuardClass = "GesktopTaskbarGuard"

	wmDestroy          = 0x0002
	wmTimer            = 0x0113
	wmAppHideTaskbar   = 0x8001
	wmAppStop          = 0x8002
	wmAppHideSnap      = 0x8003
	wmAppSnapDragStart = 0x8004
	wmAppSnapDragEnd   = 0x8005

	// snap layout 选择条的拖动探测 timer，仅在 MOVESIZESTART..END 之间运行。
	snapTimerID = 1

	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000

	eventSystemMoveSizeStart = 0x000A
	eventSystemMoveSizeEnd   = 0x000B
	eventObjectCreate        = 0x8000
	eventObjectShow          = 0x8002
	wineventOutOfContext     = 0x0000
	wineventSkipOwnProcess   = 0x0002
)

var (
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procRegisterClassExW       = user32.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32.NewProc("CreateWindowExW")
	procDestroyWindow          = user32.NewProc("DestroyWindow")
	procDefWindowProcW         = user32.NewProc("DefWindowProcW")
	procGetMessageW            = user32.NewProc("GetMessageW")
	procTranslateMessage       = user32.NewProc("TranslateMessage")
	procDispatchMessageW       = user32.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32.NewProc("PostQuitMessage")
	procPostMessageW           = user32.NewProc("PostMessageW")
	procSetTimer               = user32.NewProc("SetTimer")
	procKillTimer              = user32.NewProc("KillTimer")
	procUnregisterClassW       = user32.NewProc("UnregisterClassW")
	procUnhookWinEvent         = user32.NewProc("UnhookWinEvent")
	// user32.dll 只导出无后缀的 SetWinEventHook，它本身按 UTF-16 语义工作。
	procSetWinEventHook = user32.NewProc("SetWinEventHook")
)

// wndClassEx 与 WNDCLASSEXW 的内存布局保持一致，字段顺序不能调整。
type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  uintptr
	lpszClassName uintptr
	hIconSm       uintptr
}

// winMsg 与 MSG 的内存布局保持一致；POINT 是两个 int32，末尾还有 DWORD lPrivate。
type winMsg struct {
	hwnd     uintptr
	message  uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	ptX      int32
	ptY      int32
	lPrivate uint32
}

// taskbarEvents 是 guard 的 Win32 事件源。
// 用一个隐藏的顶层窗口接收 TaskbarCreated 广播（HWND_MESSAGE 收不到广播），
// 配合 out-of-context WinEvent 监听任务栏窗口的创建与显示。
type taskbarEvents struct {
	// 窗口和 hook 由消息循环 goroutine 写入，其他线程会读取，使用原子类型避免竞态。
	hwnd           atomic.Uintptr
	hook           atomic.Uintptr
	moveHook       atomic.Uintptr
	taskbarCreated uint32
	module         windows.Handle

	signals   chan struct{}
	loopDone  chan struct{}
	closeOnce sync.Once

	// NewCallback 创建的回调必须一直存活，因此函数值与指针都保存在结构体里。
	wndProcFn  func(uintptr, uint32, uintptr, uintptr) uintptr
	wndProcPtr uintptr
	// WinEventProc 在 C 侧返回 void，但 Go 回调必须有一个 uintptr 返回值。
	winEventFn  func(uintptr, uint32, uintptr, uint32, uint32, uint32, uint32) uintptr
	winEventPtr uintptr
}

func newTaskbarEvents() *taskbarEvents {
	e := &taskbarEvents{
		signals:  make(chan struct{}, 16),
		loopDone: make(chan struct{}),
	}
	e.wndProcFn = func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
		return e.wndProc(hwnd, message, wParam, lParam)
	}
	e.wndProcPtr = windows.NewCallback(e.wndProcFn)
	e.winEventFn = func(_ uintptr, event uint32, hwnd uintptr, idObject, idChild uint32, _, _ uint32) uintptr {
		e.onWinEvent(event, hwnd, idObject, idChild)
		return 0
	}
	e.winEventPtr = windows.NewCallback(e.winEventFn)
	return e
}

// Start 注册窗口类、创建隐藏窗口并安装 WinEvent，成功后启动消息循环。
func (e *taskbarEvents) Start() error {
	createdName, err := windows.UTF16PtrFromString("TaskbarCreated")
	if err != nil {
		return fmt.Errorf("convert TaskbarCreated name: %w", err)
	}
	ret, _, callErr := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(createdName)))
	runtime.KeepAlive(createdName)
	if ret == 0 {
		return fmt.Errorf("register TaskbarCreated message: %w", callErr)
	}
	e.taskbarCreated = uint32(ret)

	className, err := windows.UTF16PtrFromString(taskbarGuardClass)
	if err != nil {
		return fmt.Errorf("convert guard window class name: %w", err)
	}
	var module windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &module); err != nil {
		return fmt.Errorf("resolve guard module: %w", err)
	}
	e.module = module

	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   e.wndProcPtr,
		hInstance:     uintptr(module),
		lpszClassName: uintptr(unsafe.Pointer(className)),
	}
	atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(className)
	if atom == 0 {
		return fmt.Errorf("register guard window class: %w", callErr)
	}

	// 窗口的拥有者线程必须同时运行 GetMessage，否则收不到发给该窗口的消息。
	// 因此把创建窗口和安装 hook 都放到锁定的 goroutine 里，再开始消息循环。
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hwnd, _, callErr := procCreateWindowExW.Call(
			uintptr(wsExToolWindow|wsExNoActivate),
			uintptr(unsafe.Pointer(className)),
			0,
			0,
			0, 0, 0, 0,
			0, 0,
			uintptr(module),
			0,
		)
		runtime.KeepAlive(className)
		if hwnd == 0 {
			ready <- fmt.Errorf("create guard window: %w", callErr)
			return
		}
		e.hwnd.Store(hwnd)

		hook, _, callErr := procSetWinEventHook.Call(
			uintptr(eventObjectCreate),
			uintptr(eventObjectShow),
			0,
			e.winEventPtr,
			0, 0,
			uintptr(wineventOutOfContext|wineventSkipOwnProcess),
		)
		if hook == 0 {
			procDestroyWindow.Call(hwnd)
			ready <- fmt.Errorf("install taskbar win event hook: %w", callErr)
			return
		}
		e.hook.Store(hook)

		moveHook, _, moveErr := procSetWinEventHook.Call(
			uintptr(eventSystemMoveSizeStart),
			uintptr(eventSystemMoveSizeEnd),
			0,
			e.winEventPtr,
			0, 0,
			uintptr(wineventOutOfContext|wineventSkipOwnProcess),
		)
		if moveHook == 0 {
			slog.Warn("taskbar guard: move-size WinEvent hook unavailable; Snap bar may rely on window show events", "err", moveErr)
		} else {
			e.moveHook.Store(moveHook)
		}

		ready <- nil
		e.messageLoop()
	}()
	if err := <-ready; err != nil {
		e.unregisterClass()
		return err
	}
	return nil
}

// Signals 返回需要重新检查任务栏的信号；缓冲通道会合并短时间内的连续事件。
func (e *taskbarEvents) Signals() <-chan struct{} { return e.signals }

// Close 停止事件监听并等待消息循环退出，可重复调用。
func (e *taskbarEvents) Close() {
	e.closeOnce.Do(func() {
		hook := e.hook.Swap(0)
		moveHook := e.moveHook.Swap(0)
		if hwnd := e.hwnd.Load(); hwnd != 0 {
			// UnhookWinEvent 必须由安装 hook 的线程调用，DestroyWindow 必须由窗口所属线程调用；
			// 两者都交给消息循环线程，通过 wParam/lParam 把 hook 句柄带过去。
			procPostMessageW.Call(hwnd, wmAppStop, moveHook, hook)
		} else {
			if hook != 0 {
				procUnhookWinEvent.Call(hook)
			}
			if moveHook != 0 {
				procUnhookWinEvent.Call(moveHook)
			}
		}
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-e.loopDone:
		case <-timer.C:
			slog.Warn("taskbar guard: message loop did not stop in time")
		}
		e.unregisterClass()
	})
}

func (e *taskbarEvents) wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case e.taskbarCreated, wmAppHideTaskbar:
		e.signal()
		return 0
	case wmAppHideSnap:
		hideSnapLayoutBar(wParam)
		return 0
	case wmAppSnapDragStart:
		procSetTimer.Call(hwnd, snapTimerID, 25, 0)
		resetSnapProbeLog()
		return 0
	case wmAppSnapDragEnd:
		procKillTimer.Call(hwnd, snapTimerID)
		return 0
	case wmTimer:
		if wParam == snapTimerID {
			hideSnapAtTopCenter()
			return 0
		}
	case wmAppStop:
		if wParam != 0 {
			procUnhookWinEvent.Call(wParam)
		}
		if lParam != 0 {
			procUnhookWinEvent.Call(lParam)
		}
		procKillTimer.Call(hwnd, snapTimerID)
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
	return ret
}

func (e *taskbarEvents) onWinEvent(event uint32, hwnd uintptr, idObject, idChild uint32) {
	if event == eventSystemMoveSizeStart {
		procPostMessageW.Call(e.hwnd.Load(), wmAppSnapDragStart, 0, 0)
		return
	}
	if event == eventSystemMoveSizeEnd {
		procPostMessageW.Call(e.hwnd.Load(), wmAppSnapDragEnd, 0, 0)
		return
	}
	if event != eventObjectCreate && event != eventObjectShow {
		return
	}
	if hwnd == 0 {
		return
	}

	// Snap Layouts 浮层可能是 XAML 子窗口，idObject/idChild 不一定是顶层窗口，
	// 因此先按“拖拽中 + 顶部窗口”识别，再处理任务栏的窗口过滤。
	if leftMouseDown() {
		class := windowClassName(hwnd)
		if class != "" && class != "Progman" && class != "WorkerW" &&
			class != "MyGoWindow" && class != "MyGoApp" && !isTaskbarClass(class) &&
			isTopEdgeWindow(hwnd) {
			r := windowRect(hwnd)
			slog.Info("top window shown during drag",
				"class", class,
				"rect", rectFromNative(r).String(),
				"idObject", idObject,
				"idChild", idChild,
			)
		}
		if isSnapLayoutBarCandidate(hwnd, class) {
			procPostMessageW.Call(e.hwnd.Load(), wmAppHideSnap, hwnd, 0)
		}
	}

	if !shouldQueueHide(idObject, idChild) {
		return
	}
	// Out-of-context 回调投递到安装 hook 的消息线程；这里只做类名过滤和 PostMessage，
	// 不直接调用 ShowWindow 或写状态文件，避免与 guard 主循环争用 snapshot。
	var name [64]uint16
	n, err := windows.GetClassName(windows.HWND(hwnd), &name[0], int32(len(name)))
	if err != nil || n == 0 {
		return
	}
	class := windows.UTF16ToString(name[:n])
	if isTaskbarClass(class) {
		procPostMessageW.Call(e.hwnd.Load(), wmAppHideTaskbar, hwnd, 0)
	}
}

func (e *taskbarEvents) signal() {
	select {
	case e.signals <- struct{}{}:
	default:
		// 已有待处理信号，合并事件，避免任务栏事件风暴造成重复检查。
	}
}

func (e *taskbarEvents) messageLoop() {
	defer close(e.loopDone)
	var m winMsg
	for {
		ret, _, callErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		code := int32(ret)
		if code <= 0 {
			if code < 0 {
				slog.Warn("taskbar guard: get message failed", "err", callErr)
			}
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (e *taskbarEvents) unregisterClass() {
	name, err := windows.UTF16PtrFromString(taskbarGuardClass)
	if err != nil {
		return
	}
	procUnregisterClassW.Call(uintptr(unsafe.Pointer(name)), uintptr(e.module))
	runtime.KeepAlive(name)
}
