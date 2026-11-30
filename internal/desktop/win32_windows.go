//go:build windows

package desktop

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	hwndTopmost = ^uintptr(0)
	hwndBottom  = uintptr(1)

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040

	wsExToolWindow = 0x00000080

	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20

	wsCaption = 0x00C00000

	wmWindowPosChanged = 0x0047
	wmDisplayChange    = 0x007E
	wmNCDestroy        = 0x0082
	wmDpiChanged       = 0x02E0
	wmHotkey           = 0x0312

	monitorDefaultToNearest = 2
	monitorInfoPrimary      = 0x00000001
	mdtEffectiveDPI         = 0

	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14

	eventSystemForeground     = 0x0003
	eventSystemMinimizeEnd    = 0x0017
	eventObjectLocationChange = 0x800B
	objIDWindow               = 0xFFFFFFFC
	childIDSelf               = 0
	wineventOutOfContext      = 0x0000
	wineventSkipOwnProcess    = 0x0002

	abmNew      = 0
	abmRemove   = 1
	abmQueryPos = 2
	abmSetPos   = 3

	abeTop = 1

	modAlt      = 0x0001
	modControl  = 0x0002
	modNoRepeat = 0x4000
	vkB         = 0x42
)

var (
	user32Desktop   = windows.NewLazySystemDLL("user32.dll")
	shell32Desktop  = windows.NewLazySystemDLL("shell32.dll")
	shcoreDesktop   = windows.NewLazySystemDLL("shcore.dll")
	comctl32Desktop = windows.NewLazySystemDLL("comctl32.dll")

	procGetMonitorInfoW        = user32Desktop.NewProc("GetMonitorInfoW")
	procEnumDisplayMonitors    = user32Desktop.NewProc("EnumDisplayMonitors")
	procGetForegroundWindow    = user32Desktop.NewProc("GetForegroundWindow")
	procSetForegroundWindow    = user32Desktop.NewProc("SetForegroundWindow")
	procSetWindowPos           = user32Desktop.NewProc("SetWindowPos")
	procGetWindowLongPtrW      = user32Desktop.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW      = user32Desktop.NewProc("SetWindowLongPtrW")
	procIsIconic               = user32Desktop.NewProc("IsIconic")
	procIsZoomed               = user32Desktop.NewProc("IsZoomed")
	procMonitorFromWindow      = user32Desktop.NewProc("MonitorFromWindow")
	procGetWindowRect          = user32Desktop.NewProc("GetWindowRect")
	procSetWinEventHook        = user32Desktop.NewProc("SetWinEventHook")
	procUnhookWinEvent         = user32Desktop.NewProc("UnhookWinEvent")
	procRegisterWindowMessageW = user32Desktop.NewProc("RegisterWindowMessageW")
	procRegisterHotKey         = user32Desktop.NewProc("RegisterHotKey")
	procUnregisterHotKey       = user32Desktop.NewProc("UnregisterHotKey")

	procSHAppBarMessage              = shell32Desktop.NewProc("SHAppBarMessage")
	procSHQueryUserNotificationState = shell32Desktop.NewProc("SHQueryUserNotificationState")
	procGetDpiForMonitor             = shcoreDesktop.NewProc("GetDpiForMonitor")

	procSetWindowSubclass    = comctl32Desktop.NewProc("SetWindowSubclass")
	procRemoveWindowSubclass = comctl32Desktop.NewProc("RemoveWindowSubclass")
	procDefSubclassProc      = comctl32Desktop.NewProc("DefSubclassProc")
)

// rect 与 Win32 RECT 布局一致。
type rect struct {
	Left, Top, Right, Bottom int32
}

// monitorInfo 与 MONITORINFO 布局一致。
type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

// monitorInfoEx 与 MONITORINFOEXW 布局一致。
type monitorInfoEx struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
	Device  [32]uint16
}

// appBarData 与 APPBARDATA 布局一致。
type appBarData struct {
	Size        uint32
	Hwnd        uintptr
	CallbackMsg uint32
	Edge        uint32
	RC          rect
	LParam      uintptr
}

func rectFromNative(r rect) Rect {
	return Rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Bottom}
}

func monitorForWindow(hwnd uintptr) monitorInfo {
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	h, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	if h == 0 {
		return info
	}
	procGetMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&info)))
	return info
}

func monitorDPI(hMonitor uintptr) uint32 {
	var dpiX, dpiY uint32
	ret, _, _ := procGetDpiForMonitor.Call(
		hMonitor,
		mdtEffectiveDPI,
		uintptr(unsafe.Pointer(&dpiX)),
		uintptr(unsafe.Pointer(&dpiY)),
	)
	if int32(ret) < 0 || dpiX == 0 {
		return 96
	}
	return dpiX
}

func setWindowLongPtr(hwnd uintptr, index uintptr, value uintptr) uintptr {
	ret, _, _ := procSetWindowLongPtrW.Call(hwnd, index, value)
	return ret
}

func windowLongPtr(hwnd uintptr, index uintptr) uintptr {
	ret, _, _ := procGetWindowLongPtrW.Call(hwnd, index)
	return ret
}

func setWindowPos(hwnd, insertAfter uintptr, x, y, cx, cy int32, flags uintptr) bool {
	ret, _, _ := procSetWindowPos.Call(
		hwnd,
		insertAfter,
		uintptr(x),
		uintptr(y),
		uintptr(cx),
		uintptr(cy),
		flags,
	)
	return ret != 0
}

func windowRect(hwnd uintptr) rect {
	var r rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r
}

func isWindowVisible(hwnd uintptr) bool {
	return windows.IsWindowVisible(windows.HWND(hwnd))
}

func isIconic(hwnd uintptr) bool {
	ret, _, _ := procIsIconic.Call(hwnd)
	return ret != 0
}

func isZoomed(hwnd uintptr) bool {
	ret, _, _ := procIsZoomed.Call(hwnd)
	return ret != 0
}

func dwmFrameBounds(hwnd uintptr) (rect, bool) {
	var r rect
	err := windows.DwmGetWindowAttribute(windows.HWND(hwnd), dwmwaExtendedFrameBounds, unsafe.Pointer(&r), uint32(unsafe.Sizeof(r)))
	if err != nil {
		return windowRect(hwnd), false
	}
	return r, true
}

func dwmCloaked(hwnd uintptr) uint32 {
	var value uint32
	err := windows.DwmGetWindowAttribute(windows.HWND(hwnd), dwmwaCloaked, unsafe.Pointer(&value), uint32(unsafe.Sizeof(value)))
	if err != nil {
		return 0
	}
	return value
}

func rectCovers(outer, inner rect, tolerance int32) bool {
	return abs32(outer.Left-inner.Left) <= tolerance &&
		abs32(outer.Top-inner.Top) <= tolerance &&
		abs32(outer.Right-inner.Right) <= tolerance &&
		abs32(outer.Bottom-inner.Bottom) <= tolerance
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func mulDiv(n, num, den int32) int32 {
	if den == 0 {
		return n
	}
	return int32(int64(n) * int64(num) / int64(den))
}

func barHeightPx(dpi uint32) int32 {
	if dpi == 0 {
		dpi = 96
	}
	return mulDiv(32, int32(dpi), 96)
}

// subclass callback 的哈希表：回调在 UI 线程执行，使用 sync.Map 兼容窗口销毁时的并发读取。
var subclassTargets sync.Map // map[uintptr]*BarAppBar

func registerSubclassTarget(hwnd uintptr, target *BarAppBar) {
	subclassTargets.Store(hwnd, target)
}

func lookupSubclassTarget(hwnd uintptr) (*BarAppBar, bool) {
	v, ok := subclassTargets.Load(hwnd)
	if !ok {
		return nil, false
	}
	target, ok := v.(*BarAppBar)
	return target, ok
}

func unregisterSubclassTarget(hwnd uintptr) {
	subclassTargets.Delete(hwnd)
}
