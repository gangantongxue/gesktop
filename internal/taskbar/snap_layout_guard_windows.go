//go:build windows

package taskbar

import (
	"log/slog"
	"path/filepath"
	"strings"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	vkLButton               = 0x01
	gaRoot                  = 2
	monitorDefaultToNearest = 2
	gwlExStyle              = ^uintptr(19) // -20
	wsExTopmost             = 0x00000008
)

var (
	procGetAsyncKeyState    = user32.NewProc("GetAsyncKeyState")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procGetAncestor         = user32.NewProc("GetAncestor")
	procGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	procWindowFromPoint     = user32.NewProc("WindowFromPoint")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
)

type cursorPoint struct{ X, Y int32 }

var snapProbeLogged atomic.Bool

// isSnapLayoutBarCandidate 识别拖动窗口到屏幕顶部时出现的 Snap Layouts 选择条。
// 它通常是没有标题、位于顶部中央的 XAML 浮层；用“鼠标左键按下 + 顶部中央 +
// 尺寸范围”过滤，避免误伤任务栏、开始菜单、通知中心和 Alt+Tab。
func isSnapLayoutBarCandidate(hwnd uintptr, class string) bool {
	if hwnd == 0 || !leftMouseDown() {
		return false
	}
	if class == "Progman" || class == "WorkerW" || class == "MyGoWindow" || class == "MyGoApp" {
		return false
	}
	if isTaskbarClass(class) {
		return false
	}
	candidate := hwnd
	root, _, _ := procGetAncestor.Call(hwnd, gaRoot)
	if root != 0 {
		candidate = root
	}
	if !isTopmostWindow(candidate) || !isShellProcess(candidate) {
		return false
	}
	r := windowRect(hwnd)
	width, height := r.Right-r.Left, r.Bottom-r.Top
	// 顶部 Snap 条在不同 Windows 版本上的宽度/位置略有差异；
	// 这里只排除明显不可能的形状，尽量让筛选条件覆盖 22H2–26H2。
	if width < 150 || width > 1600 || height < 20 || height > 600 {
		return false
	}
	return isTopEdgeWindow(hwnd)
}

// isTopEdgeWindow 只判断窗口是否位于某个显示器顶部附近，不做尺寸过滤。
// 用于诊断日志和更宽松的 Snap 条识别。
func isTopEdgeWindow(hwnd uintptr) bool {
	r := windowRect(hwnd)
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return false
	}
	var info monitorInfoEx
	info.Size = uint32(unsafe.Sizeof(info))
	monitor, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if monitor == 0 {
		return false
	}
	procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if info.Monitor.Right <= info.Monitor.Left {
		return false
	}
	return r.Top >= info.Monitor.Top-10 && r.Top <= info.Monitor.Top+300
}

// hideSnapLayoutBar 隐藏已经识别出的原生布局浮层。
// 如果事件来自 XAML 子窗口，优先隐藏其顶层根，避免只隐藏内容留下空壳。
func hideSnapLayoutBar(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	class := windowClassName(hwnd)
	if !isSnapLayoutBarCandidate(hwnd, class) {
		root, _, _ := procGetAncestor.Call(hwnd, gaRoot)
		if root == 0 || root == hwnd || !isSnapLayoutBarCandidate(root, windowClassName(root)) {
			return
		}
		hwnd = root
		class = windowClassName(root)
	}
	r := windowRect(hwnd)
	showWindow(hwnd, swHide)
	slog.Info("hid Windows Snap layout bar",
		"class", class,
		"rect", rectFromNative(r).String(),
		"hwnd", hwnd,
	)
}

// resetSnapProbeLog 在每次开始拖动时允许记录一次探测窗口，
// 方便在过滤条件仍未命中时从日志看到原生布局窗口的真实 class/rect。
func resetSnapProbeLog() {
	snapProbeLogged.Store(false)
}

// hideSnapAtTopCenter 在窗口拖动期间由 25ms WM_TIMER 触发。
// WinEvent 的 SHOW 事件可能来自 XAML 子窗口或根本不触发，因此用鼠标位置
// 在顶部中央做少量 WindowFromPoint 探测，发现原生 Snap 布局条就隐藏。
func hideSnapAtTopCenter() {
	if !leftMouseDown() {
		return
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		return
	}
	var info monitorInfoEx
	info.Size = uint32(unsafe.Sizeof(info))
	monitor, _, _ := procMonitorFromWindow.Call(fg, monitorDefaultToNearest)
	if monitor == 0 {
		return
	}
	procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if info.Monitor.Right <= info.Monitor.Left {
		return
	}
	centerX := (info.Monitor.Left + info.Monitor.Right) / 2
	ys := []int32{
		info.Monitor.Top + 20,
		info.Monitor.Top + 60,
		info.Monitor.Top + 100,
		info.Work.Top + 20,
		info.Work.Top + 60,
		info.Work.Top + 100,
		info.Work.Top + 140,
	}
	for _, y := range ys {
		packed := uintptr(uint32(centerX)) | uintptr(uint32(y))<<32
		hwnd, _, _ := procWindowFromPoint.Call(packed)
		if hwnd == 0 || hwnd == fg {
			continue
		}
		root, _, _ := procGetAncestor.Call(hwnd, gaRoot)
		if root == fg {
			continue
		}
		class := windowClassName(hwnd)
		if isSnapLayoutBarCandidate(hwnd, class) {
			hideSnapLayoutBar(hwnd)
			return
		}
		if root != 0 && root != hwnd && isSnapLayoutBarCandidate(root, windowClassName(root)) {
			hideSnapLayoutBar(root)
			return
		}
		if snapProbeLogged.CompareAndSwap(false, true) {
			r := windowRect(hwnd)
			slog.Info("snap probe window",
				"class", class,
				"rect", rectFromNative(r).String(),
			)
		}
	}
}

func leftMouseDown() bool {
	ret, _, _ := procGetAsyncKeyState.Call(vkLButton)
	return ret&0x8000 != 0
}

func isTopmostWindow(hwnd uintptr) bool {
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	return ex&wsExTopmost != 0
}

func isShellProcess(hwnd uintptr) bool {
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if pid == 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil || size == 0 {
		return false
	}
	name := strings.ToLower(filepath.Base(windows.UTF16ToString(buf[:size])))
	switch name {
	case "explorer.exe", "shellexperiencehost.exe", "startmenuexperiencehost.exe":
		return true
	default:
		return false
	}
}

func windowRect(hwnd uintptr) rect {
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func windowClassName(hwnd uintptr) string {
	var buf [256]uint16
	n, err := windows.GetClassName(windows.HWND(hwnd), &buf[0], int32(len(buf)))
	if err != nil || n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func rectFromNative(r rect) Rect {
	return Rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Bottom}
}
