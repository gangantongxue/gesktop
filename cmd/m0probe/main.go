//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	ntdll    = windows.NewLazySystemDLL("ntdll.dll")

	procRtlGetVersion                = ntdll.NewProc("RtlGetVersion")
	procGetForegroundWindow          = user32.NewProc("GetForegroundWindow")
	procGetWindowTextW               = user32.NewProc("GetWindowTextW")
	procGetClassNameW                = user32.NewProc("GetClassNameW")
	procGetWindowThreadProcessId     = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowRect                = user32.NewProc("GetWindowRect")
	procGetWindowLongW               = user32.NewProc("GetWindowLongW")
	procIsWindow                     = user32.NewProc("IsWindow")
	procIsWindowVisible              = user32.NewProc("IsWindowVisible")
	procIsIconic                     = user32.NewProc("IsIconic")
	procShowWindow                   = user32.NewProc("ShowWindow")
	procFindWindowW                  = user32.NewProc("FindWindowW")
	procEnumDisplayMonitors          = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	procRegisterClassExW             = user32.NewProc("RegisterClassExW")
	procCreateWindowExW              = user32.NewProc("CreateWindowExW")
	procDestroyWindow                = user32.NewProc("DestroyWindow")
	procDefWindowProcW               = user32.NewProc("DefWindowProcW")
	procPostQuitMessage              = user32.NewProc("PostQuitMessage")
	procPeekMessageW                 = user32.NewProc("PeekMessageW")
	procTranslateMessage             = user32.NewProc("TranslateMessage")
	procDispatchMessageW             = user32.NewProc("DispatchMessageW")
	procSetWindowPos                 = user32.NewProc("SetWindowPos")
	procGetDpiForMonitor             = shcore.NewProc("GetDpiForMonitor")
	procDwmGetWindowAttribute        = dwmapi.NewProc("DwmGetWindowAttribute")
	procSHAppBarMessage              = shell32.NewProc("SHAppBarMessage")
	procSHQueryUserNotificationState = shell32.NewProc("SHQueryUserNotificationState")
	procQueryFullProcessImageNameW   = kernel32.NewProc("QueryFullProcessImageNameW")
)

const (
	swHide = 0
	swShow = 5

	abmNew      = 0
	abmRemove   = 1
	abmQueryPos = 2
	abmSetPos   = 3
	abmGetState = 4
	abmSetState = 10

	absAutoHide    = 1
	absAlwaysOnTop = 2

	abeLeft   = 0
	abeTop    = 1
	abeRight  = 2
	abeBottom = 3

	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20
	wsCaption  = 0x00C00000

	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExNoActivate = 0x08000000
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000

	swpNoActivate = 0x0010
	swpShowWindow = 0x0040

	wmDestroy = 0x0002
	wmClose   = 0x0010
	pmRemove  = 0x0001

	monitorDefaultToNearest = 2
	mdtEffectiveDpi         = 0

	dwmaExtendedFrameBounds = 9
	dwmaCloaked             = 14
)

type osVersionInfo struct {
	Size        uint32
	Major       uint32
	Minor       uint32
	Build       uint32
	PlatformID  uint32
	CSDVersion  [128]uint16
	ServicePack uint16
	Suite       uint16
	ProductType byte
	Reserved    byte
}

type rect struct {
	Left, Top, Right, Bottom int32
}

func (r rect) String() string {
	return fmt.Sprintf("[%d,%d,%d,%d](%dx%d)", r.Left, r.Top, r.Right, r.Bottom, r.Right-r.Left, r.Bottom-r.Top)
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type appBarData struct {
	Size        uint32
	Hwnd        uintptr
	CallbackMsg uint32
	Edge        uint32
	RC          rect
	LParam      uintptr
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type monitorSample struct {
	Name    string
	Monitor rect
	Work    rect
	DPI     uint32
	Primary bool
}

type taskbarSnapshot struct {
	PrimaryHandle    uintptr
	PrimaryVisible   bool
	Secondary        []uintptr
	SecondaryVisible []bool
	AutoHideState    uintptr
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "baseline":
		cmdBaseline()
	case "m0-1-3":
		cmdM013()
	case "m0-4-before":
		cmdM04Before()
	case "m0-4-after":
		cmdM04After()
	case "m0-5":
		cmdM05()
	case "m0-6":
		cmdM06()
	case "m0-fullscreen":
		cmdM0Fullscreen()
	case "sample-once":
		sampleForeground(1, strings.Join(os.Args[2:], " "))
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println("usage: m0probe <baseline|m0-1-3|m0-4-before|m0-4-after|m0-5|m0-6>")
}

func cmdBaseline() {
	printVersion()
	printMonitors("baseline")
	printTaskbarSnapshot("baseline")
}

func cmdM013() {
	printVersion()
	fmt.Println("\n== before ==")
	printMonitors("before")
	snap := snapshotTaskbar()
	printTaskbarSnapshotStruct("before", snap)

	// M0-1
	fmt.Println("\n== M0-1: ABM_SETSTATE(ABS_AUTOHIDE) + SW_HIDE ==")
	restore1 := applyAutoHideAndHide(snap)
	time.Sleep(750 * time.Millisecond)
	printMonitors("m0-1")
	printTaskbarSnapshot("m0-1")
	printABMState("m0-1")

	// M0-2: AppBar on top, 32 DIPs
	fmt.Println("\n== M0-2: ABM_NEW/QUERYPOS/SETPOS ABE_TOP 32 DIPs ==")
	appbar, err := registerTopAppBar(32)
	if err != nil {
		fmt.Printf("m0-2 register error: %v\n", err)
	} else {
		time.Sleep(500 * time.Millisecond)
		printMonitors("m0-2")
		printABMState("m0-2")
		fmt.Printf("m0-2 appbar hwnd=0x%x rc=%s\n", appbar.hwnd, appbar.rc)
		// M0-3
		fmt.Println("\n== M0-3: ABM_REMOVE ==")
		removeTopAppBar(appbar)
		time.Sleep(500 * time.Millisecond)
		printMonitors("m0-3")
		printABMState("m0-3")
	}

	fmt.Println("\n== restore M0-1 ==")
	restore1()
	time.Sleep(750 * time.Millisecond)
	printMonitors("after-restore")
	printTaskbarSnapshot("after-restore")
	printABMState("after-restore")
}

func cmdM04Before() {
	printVersion()
	fmt.Println("\n== m0-4-before ==")
	printMonitors("m0-4-before")
	printTaskbarSnapshot("m0-4-before")
	printABMState("m0-4-before")
	fmt.Println("ACTION: please restart Explorer now, then run: m0probe m0-4-after")
}

func cmdM04After() {
	printVersion()
	fmt.Println("\n== m0-4-after ==")
	printMonitors("m0-4-after")
	printTaskbarSnapshot("m0-4-after")
	printABMState("m0-4-after")
}

func cmdM05() {
	printVersion()
	fmt.Println("M0-5 interactive sampler. Bring target window to foreground, then press Enter to sample. Type 'q' + Enter to quit.")
	scanner := bufio.NewScanner(os.Stdin)
	i := 0
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			return
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "q" || line == "quit" || line == "exit" {
			return
		}
		i++
		sampleForeground(i, line)
	}
}

func cmdM06() {
	printVersion()
	fmt.Println("M0-6: creating temporary topmost 32px bar. Press Enter to close it.")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hwnd, err := createProbeTopBar()
	if err != nil {
		fmt.Printf("create top bar error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("topbar hwnd=0x%x\n", hwnd)

	done := make(chan struct{})
	go func() {
		bufio.NewScanner(os.Stdin).Scan()
		close(done)
	}()

	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			procDestroyWindow.Call(hwnd)
			drainMessages(200 * time.Millisecond)
			fmt.Println("topbar closed")
			return
		case <-ticker.C:
			pumpMessages()
		}
	}
}

func printVersion() {
	var v osVersionInfo
	v.Size = uint32(unsafe.Sizeof(v))
	r, _, err := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&v)))
	fmt.Printf("RtlGetVersion: ret=%d err=%v major=%d minor=%d build=%d >=22000=%v\n", r, err, v.Major, v.Minor, v.Build, v.Build >= 22000)
}

func printABMState(label string) {
	state, _, err := procSHAppBarMessage.Call(abmGetState, uintptr(unsafe.Pointer(&appBarData{Size: uint32(unsafe.Sizeof(appBarData{}))})))
	fmt.Printf("%s ABM_GETSTATE=%d (AUTOHIDE=%v ALWAYSONTOP=%v) err=%v\n", label, state, state&absAutoHide != 0, state&absAlwaysOnTop != 0, err)
}

func printMonitors(label string) {
	mons := enumerateMonitors()
	for i, m := range mons {
		fmt.Printf("%s monitor[%d] name=%s primary=%v dpi=%d monitor=%s work=%s workBottom==monitorBottom=%v workTop==monitorTop+32px? workTop=%d expectedTopFor32dip=%d\n",
			label, i, m.Name, m.Primary, m.DPI, m.Monitor, m.Work,
			m.Work.Bottom == m.Monitor.Bottom,
			m.Work.Top, m.Monitor.Top+int32(mulDiv(32, int(m.DPI), 96)))
	}
}

func snapshotTaskbar() taskbarSnapshot {
	s := taskbarSnapshot{}
	s.PrimaryHandle = findWindow("Shell_TrayWnd")
	if s.PrimaryHandle != 0 {
		s.PrimaryVisible = isWindowVisible(s.PrimaryHandle)
	}
	for _, h := range findSecondaryTaskbars() {
		s.Secondary = append(s.Secondary, h)
		s.SecondaryVisible = append(s.SecondaryVisible, isWindowVisible(h))
	}
	state, _, _ := procSHAppBarMessage.Call(abmGetState, uintptr(unsafe.Pointer(&appBarData{Size: uint32(unsafe.Sizeof(appBarData{}))})))
	s.AutoHideState = state
	return s
}

func printTaskbarSnapshot(label string) {
	printTaskbarSnapshotStruct(label, snapshotTaskbar())
}

func printTaskbarSnapshotStruct(label string, s taskbarSnapshot) {
	fmt.Printf("%s taskbar primary=0x%x visible=%v ABM_GETSTATE=%d\n", label, s.PrimaryHandle, s.PrimaryVisible, s.AutoHideState)
	for i, h := range s.Secondary {
		v := false
		if i < len(s.SecondaryVisible) {
			v = s.SecondaryVisible[i]
		}
		fmt.Printf("%s taskbar secondary[%d]=0x%x visible=%v\n", label, i, h, v)
	}
}

func applyAutoHideAndHide(snap taskbarSnapshot) func() {
	var abd appBarData
	abd.Size = uint32(unsafe.Sizeof(abd))
	abd.LParam = absAutoHide
	r, _, err := procSHAppBarMessage.Call(abmSetState, uintptr(unsafe.Pointer(&abd)))
	fmt.Printf("m0-1 ABM_SETSTATE(ABS_AUTOHIDE) ret=%d err=%v\n", r, err)
	hideTaskbars()
	return func() {
		var r2 uintptr
		var err2 error
		abd2 := appBarData{Size: uint32(unsafe.Sizeof(appBarData{})), LParam: snap.AutoHideState}
		r2, _, err2 = procSHAppBarMessage.Call(abmSetState, uintptr(unsafe.Pointer(&abd2)))
		fmt.Printf("restore ABM_SETSTATE(original=%d) ret=%d err=%v\n", snap.AutoHideState, r2, err2)
		restoreTaskbars(snap)
	}
}

func hideTaskbars() {
	if h := findWindow("Shell_TrayWnd"); h != 0 {
		procShowWindow.Call(h, swHide)
	}
	for _, h := range findSecondaryTaskbars() {
		procShowWindow.Call(h, swHide)
	}
}

func restoreTaskbars(snap taskbarSnapshot) {
	if snap.PrimaryHandle != 0 && snap.PrimaryVisible && isWindow(snap.PrimaryHandle) {
		procShowWindow.Call(snap.PrimaryHandle, swShow)
	}
	for i, h := range snap.Secondary {
		visible := false
		if i < len(snap.SecondaryVisible) {
			visible = snap.SecondaryVisible[i]
		}
		if h != 0 && visible && isWindow(h) {
			procShowWindow.Call(h, swShow)
		}
	}
}

type appbarProbe struct {
	hwnd uintptr
	rc   rect
}

func registerTopAppBar(heightDIP int) (*appbarProbe, error) {
	runtime.LockOSThread()
	// Keep thread locked for window lifetime; caller runs on main goroutine in this short command.
	className, _ := windows.UTF16PtrFromString("GesktopM0ProbeAppBar")
	wndProc := windows.NewCallback(func(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
		if msg == wmDestroy || msg == wmClose {
			procPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return r
	})
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: wndProc, ClassName: className}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	hwnd, _, err := procCreateWindowExW.Call(
		wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		0,
		uintptr(wsPopup),
		0, 0, 0, 0,
		0, 0, 0, 0,
	)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW failed: %v", err)
	}

	mon := primaryMonitor()
	dpi := mon.DPI
	if dpi == 0 {
		dpi = 96
	}
	hpx := int32(mulDiv(heightDIP, int(dpi), 96))
	abd := appBarData{Size: uint32(unsafe.Sizeof(appBarData{})), Hwnd: hwnd, Edge: abeTop}
	abd.RC = rect{Left: mon.Monitor.Left, Top: mon.Monitor.Top, Right: mon.Monitor.Right, Bottom: mon.Monitor.Top + hpx}
	r1, _, e1 := procSHAppBarMessage.Call(abmNew, uintptr(unsafe.Pointer(&abd)))
	fmt.Printf("ABM_NEW ret=%d err=%v\n", r1, e1)
	r2, _, e2 := procSHAppBarMessage.Call(abmQueryPos, uintptr(unsafe.Pointer(&abd)))
	fmt.Printf("ABM_QUERYPOS ret=%d err=%v rc=%s\n", r2, e2, abd.RC)
	abd.RC.Bottom = abd.RC.Top + hpx
	r3, _, e3 := procSHAppBarMessage.Call(abmSetPos, uintptr(unsafe.Pointer(&abd)))
	fmt.Printf("ABM_SETPOS ret=%d err=%v rc=%s\n", r3, e3, abd.RC)
	procSetWindowPos.Call(hwnd, ^uintptr(0), uintptr(abd.RC.Left), uintptr(abd.RC.Top), uintptr(abd.RC.Right-abd.RC.Left), uintptr(abd.RC.Bottom-abd.RC.Top), swpNoActivate|swpShowWindow)
	pumpMessages()
	return &appbarProbe{hwnd: hwnd, rc: abd.RC}, nil
}

func removeTopAppBar(p *appbarProbe) {
	if p == nil || p.hwnd == 0 {
		return
	}
	abd := appBarData{Size: uint32(unsafe.Sizeof(appBarData{})), Hwnd: p.hwnd}
	r, _, err := procSHAppBarMessage.Call(abmRemove, uintptr(unsafe.Pointer(&abd)))
	fmt.Printf("ABM_REMOVE ret=%d err=%v\n", r, err)
	procDestroyWindow.Call(p.hwnd)
	pumpMessages()
}

func createProbeTopBar() (uintptr, error) {
	className, _ := windows.UTF16PtrFromString("GesktopM0ProbeTopBar")
	wndProc := windows.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
		switch message {
		case wmClose:
			procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		return r
	})
	hInst := getModuleHandle()
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: wndProc, Instance: hInst, ClassName: className, Background: 5}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	mon := primaryMonitor()
	dpi := mon.DPI
	if dpi == 0 {
		dpi = 96
	}
	h := int32(mulDiv(32, int(dpi), 96))
	hwnd, _, err := procCreateWindowExW.Call(
		wsExTopmost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		0,
		uintptr(wsPopup|wsVisible),
		uintptr(mon.Monitor.Left), uintptr(mon.Monitor.Top), uintptr(mon.Monitor.Right-mon.Monitor.Left), uintptr(h),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("CreateWindowExW: %v", err)
	}
	procSetWindowPos.Call(hwnd, ^uintptr(0), uintptr(mon.Monitor.Left), uintptr(mon.Monitor.Top), uintptr(mon.Monitor.Right-mon.Monitor.Left), uintptr(h), swpNoActivate|swpShowWindow)
	// Paint simple color by invalidating; default background brush gives white-ish. Good enough for visibility.
	return hwnd, nil
}

func sampleForeground(i int, note string) {
	hwnd := getForegroundWindow()
	if hwnd == 0 {
		fmt.Printf("sample[%d] no foreground window\n", i)
		return
	}
	title := getWindowText(hwnd)
	class := getClassName(hwnd)
	pid := getWindowPID(hwnd)
	procName := processImageName(pid)
	style := getWindowLong(hwnd, gwlStyle)
	exStyle := getWindowLong(hwnd, gwlExStyle)
	visible := isWindowVisible(hwnd)
	iconic := isIconic(hwnd)
	cloaked := dwmCloaked(hwnd)
	frame := dwmFrameBounds(hwnd)
	var wr rect
	procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
	monH := monitorFromWindow(hwnd)
	mon := monitorInfoFromHandle(monH)
	quns := queryUserNotificationState()
	covered := rectCovers(frame, mon.Monitor, 2)
	fmt.Printf("sample[%d] note=%q hwnd=0x%x pid=%d proc=%q title=%q class=%q visible=%v iconic=%v cloaked=%d style=0x%x ex=0x%x hasCaption=%v frame=%s winRect=%s mon=%s work=%s coversMonitor=%v QUNS=%d(%s)\n",
		i, note, hwnd, pid, procName, title, class, visible, iconic, cloaked, style, exStyle, style&wsCaption != 0,
		frame, wr, mon.Monitor, mon.Work, covered, quns, qunsName(quns))
}

func qunsName(v uint32) string {
	switch v {
	case 1:
		return "QUNS_NOT_PRESENT"
	case 2:
		return "QUNS_BUSY"
	case 3:
		return "QUNS_RUNNING_D3D_FULL_SCREEN"
	case 4:
		return "QUNS_PRESENTATION_MODE"
	case 5:
		return "QUNS_ACCEPTS_NOTIFICATIONS"
	case 6:
		return "QUNS_QUIET_TIME"
	case 7:
		return "QUNS_APP"
	default:
		return "UNKNOWN"
	}
}

func queryUserNotificationState() uint32 {
	var state uint32
	r, _, err := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state)))
	if int32(r) < 0 {
		fmt.Printf("SHQueryUserNotificationState error ret=0x%x err=%v\n", r, err)
		return 0
	}
	return state
}

func rectCovers(a, b rect, tol int32) bool {
	return abs32(a.Left-b.Left) <= tol && abs32(a.Top-b.Top) <= tol && abs32(a.Right-b.Right) <= tol && abs32(a.Bottom-b.Bottom) <= tol
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func getForegroundWindow() uintptr { r, _, _ := procGetForegroundWindow.Call(); return r }

func getWindowText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

func getClassName(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func getWindowPID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func processImageName(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return fmt.Sprintf("<open err:%v>", err)
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageNameW.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

func getWindowLong(hwnd, index uintptr) uintptr {
	r, _, _ := procGetWindowLongW.Call(hwnd, index)
	return r
}
func isWindow(hwnd uintptr) bool        { r, _, _ := procIsWindow.Call(hwnd); return r != 0 }
func isWindowVisible(hwnd uintptr) bool { r, _, _ := procIsWindowVisible.Call(hwnd); return r != 0 }
func isIconic(hwnd uintptr) bool        { r, _, _ := procIsIconic.Call(hwnd); return r != 0 }

func dwmCloaked(hwnd uintptr) uint32 {
	var v uint32
	r, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmaCloaked, uintptr(unsafe.Pointer(&v)), unsafe.Sizeof(v))
	if int32(r) < 0 {
		return 0xFFFFFFFF
	}
	return v
}

func dwmFrameBounds(hwnd uintptr) rect {
	var rct rect
	ret, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmaExtendedFrameBounds, uintptr(unsafe.Pointer(&rct)), unsafe.Sizeof(rct))
	if int32(ret) < 0 {
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rct)))
	}
	return rct
}

func monitorFromWindow(hwnd uintptr) uintptr {
	r, _, _ := user32.NewProc("MonitorFromWindow").Call(hwnd, monitorDefaultToNearest)
	return r
}

func monitorInfoFromHandle(h uintptr) monitorSample {
	if h == 0 {
		return monitorSample{}
	}
	var mi monitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&mi)))
	return monitorSample{Monitor: mi.Monitor, Work: mi.Work, DPI: monitorDPI(h), Primary: mi.Flags&1 != 0}
}

func primaryMonitor() monitorSample {
	mons := enumerateMonitors()
	for _, m := range mons {
		if m.Primary {
			return m
		}
	}
	if len(mons) > 0 {
		return mons[0]
	}
	return monitorSample{}
}

func enumerateMonitors() []monitorSample {
	var mons []monitorSample
	cb := windows.NewCallback(func(hMonitor, hdc, lprcMonitor, lParam uintptr) uintptr {
		var mi monitorInfo
		mi.Size = uint32(unsafe.Sizeof(mi))
		if r, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&mi))); r == 0 {
			return 1
		}
		name := ""
		// GetMonitorInfoW with MONITORINFOEXW would give name; skip for brevity.
		mons = append(mons, monitorSample{Name: name, Monitor: mi.Monitor, Work: mi.Work, DPI: monitorDPI(hMonitor), Primary: mi.Flags&1 != 0})
		return 1
	})
	procEnumDisplayMonitors.Call(0, 0, cb, 0)
	runtime.KeepAlive(cb)
	return mons
}

func monitorDPI(h uintptr) uint32 {
	var dpiX, dpiY uint32
	r, _, _ := procGetDpiForMonitor.Call(h, mdtEffectiveDpi, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
	if int32(r) < 0 {
		return 96
	}
	return dpiX
}

func findWindow(class string) uintptr {
	ptr, _ := windows.UTF16PtrFromString(class)
	h, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(ptr)), 0)
	return h
}

func findSecondaryTaskbars() []uintptr {
	var hs []uintptr
	var prev uintptr
	classPtr, _ := windows.UTF16PtrFromString("Shell_SecondaryTrayWnd")
	for i := 0; i < 64; i++ {
		h, _, _ := user32.NewProc("FindWindowExW").Call(0, prev, uintptr(unsafe.Pointer(classPtr)), 0)
		if h == 0 {
			break
		}
		hs = append(hs, h)
		prev = h
	}
	return hs
}

func getModuleHandle() uintptr { h, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0); return h }

func pumpMessages() {
	var m msg
	for {
		r, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
		if r == 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func drainMessages(d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		pumpMessages()
		time.Sleep(10 * time.Millisecond)
	}
}

func mulDiv(n, num, den int) int {
	return int(int64(n) * int64(num) / int64(den))
}

func parseInt(s string, def int) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}

var _ = errors.New

func cmdM0Fullscreen() {
	printVersion()
	fmt.Println("M0 fullscreen probe: creating borderless fullscreen window covering primary monitor. Press Enter to close.")
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	className, _ := windows.UTF16PtrFromString("GesktopM0ProbeFullscreen")
	wndProc := windows.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
		switch message {
		case wmClose:
			procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			procPostQuitMessage.Call(0)
			return 0
		}
		r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(message), wParam, lParam)
		return r
	})
	hInst := getModuleHandle()
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: wndProc, Instance: hInst, ClassName: className, Background: 6}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	mon := primaryMonitor()
	hwnd, _, err := procCreateWindowExW.Call(
		wsExToolWindow,
		uintptr(unsafe.Pointer(className)),
		0,
		uintptr(wsPopup|wsVisible),
		uintptr(mon.Monitor.Left), uintptr(mon.Monitor.Top), uintptr(mon.Monitor.Right-mon.Monitor.Left), uintptr(mon.Monitor.Bottom-mon.Monitor.Top),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		fmt.Printf("CreateWindowExW failed: %v\n", err)
		os.Exit(1)
	}
	procSetWindowPos.Call(hwnd, ^uintptr(1), uintptr(mon.Monitor.Left), uintptr(mon.Monitor.Top), uintptr(mon.Monitor.Right-mon.Monitor.Left), uintptr(mon.Monitor.Bottom-mon.Monitor.Top), swpNoActivate|swpShowWindow)
	fmt.Printf("fullscreen hwnd=0x%x rect=%s\n", hwnd, mon.Monitor)
	done := make(chan struct{})
	go func() { bufio.NewScanner(os.Stdin).Scan(); close(done) }()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			procDestroyWindow.Call(hwnd)
			drainMessages(200 * time.Millisecond)
			fmt.Println("fullscreen closed")
			return
		case <-ticker.C:
			pumpMessages()
		}
	}
}
