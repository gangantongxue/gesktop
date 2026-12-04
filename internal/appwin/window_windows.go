//go:build windows

package appwin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	gwOwner = 4

	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20

	wsExToolWindow  = 0x00000080
	wsExNoActivate  = 0x08000000
	wmClose         = 0x0010
	swMinimize      = 6
	swRestore       = 9
	swShowNormal    = 1
	dwmwaCloaked    = 14
	appFrameClass   = "ApplicationFrameWindow"
	coreWindowClass = "Windows.UI.Core.CoreWindow"
)

var (
	user32App   = windows.NewLazySystemDLL("user32.dll")
	dwmapiApp   = windows.NewLazySystemDLL("dwmapi.dll")
	shell32App  = windows.NewLazySystemDLL("shell32.dll")
	kernel32App = windows.NewLazySystemDLL("kernel32.dll")

	procEnumWindows               = user32App.NewProc("EnumWindows")
	procEnumChildWindows          = user32App.NewProc("EnumChildWindows")
	procGetWindow                 = user32App.NewProc("GetWindow")
	procGetWindowTextW            = user32App.NewProc("GetWindowTextW")
	procGetClassNameW             = user32App.NewProc("GetClassNameW")
	procGetWindowThreadProcessId  = user32App.NewProc("GetWindowThreadProcessId")
	procGetWindowLongPtrW         = user32App.NewProc("GetWindowLongPtrW")
	procIsWindowVisible           = user32App.NewProc("IsWindowVisible")
	procIsIconic                  = user32App.NewProc("IsIconic")
	procGetForegroundWindow       = user32App.NewProc("GetForegroundWindow")
	procSetForegroundWindow       = user32App.NewProc("SetForegroundWindow")
	procBringWindowToTop          = user32App.NewProc("BringWindowToTop")
	procShowWindow                = user32App.NewProc("ShowWindow")
	procPostMessageW              = user32App.NewProc("PostMessageW")
	procGetCurrentThreadId        = kernel32App.NewProc("GetCurrentThreadId")
	procAttachThreadInput         = user32App.NewProc("AttachThreadInput")
	procGetWindowRect             = user32App.NewProc("GetWindowRect")
	procDwmGetWindowAttribute     = dwmapiApp.NewProc("DwmGetWindowAttribute")
	procDwmSetWindowAttribute     = dwmapiApp.NewProc("DwmSetWindowAttribute")
	procShellExecuteW             = shell32App.NewProc("ShellExecuteW")
	procSHQueryRecycleBinW        = shell32App.NewProc("SHQueryRecycleBinW")
	procGetApplicationUserModel   = kernel32App.NewProc("GetApplicationUserModelId")
	procQueryFullProcessImageName = kernel32App.NewProc("QueryFullProcessImageNameW")
)

// 这些窗口属于系统外壳，不是用户应用。
var shellClasses = map[string]struct{}{
	"Progman":                               {},
	"WorkerW":                               {},
	"Shell_TrayWnd":                         {},
	"Shell_SecondaryTrayWnd":                {},
	"NotifyIconOverflowWindow":              {},
	"TopLevelWindowForOverflowXamlIsland":   {},
	"ApplicationManager_DesktopShellWindow": {},
	"MultitaskingViewFrame":                 {},
	"ForegroundStaging":                     {},
	"XamlExplorerHostIslandWindow":          {},
	"Shell_InputSwitchTopLevelWindow":       {},
	"TaskListThumbnailWnd":                  {},
	"TaskSwitcherWnd":                       {},
	coreWindowClass:                         {},
	"IME":                                   {},
	"MSCTFIME UI":                           {},
	"Default IME":                           {},
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

// Apps 枚举当前桌面上可见的应用窗口，按 Alt+Tab 的 z 序从最前到最后分组。
// 结果只包含有标题、未 cloaked 且属于其它进程的普通顶层窗口。
func Apps() []App {
	apps := make([]App, 0, 32)
	index := make(map[string]int, 32)
	pids := make(map[uint32]procInfo, 16)
	foreground := getForegroundWindow()
	own := windows.GetCurrentProcessId()

	enumChild := func(parent uintptr) uint32 {
		var child uint32
		cb := windows.NewCallback(func(hwnd, _ uintptr) uintptr {
			pid := windowPID(hwnd)
			if pid != 0 && pid != windowPID(parent) {
				child = pid
				return 0
			}
			return 1
		})
		procEnumChildWindows.Call(parent, cb, 0)
		return child
	}

	cb := windows.NewCallback(func(hwnd, _ uintptr) uintptr {
		if !isWindowVisible(hwnd) || getWindow(hwnd, gwOwner) != 0 {
			return 1
		}
		ex := windowLong(hwnd, gwlExStyle)
		if ex&wsExToolWindow != 0 || ex&wsExNoActivate != 0 {
			return 1
		}
		class := className(hwnd)
		if _, skip := shellClasses[class]; skip {
			return 1
		}
		title := windowText(hwnd)
		if strings.TrimSpace(title) == "" {
			return 1
		}
		if cloaked(hwnd) {
			return 1
		}
		if emptyRect(hwnd) {
			return 1
		}

		pid := windowPID(hwnd)
		if pid == 0 || pid == own {
			return 1
		}
		info, ok := pids[pid]
		if !ok {
			info = processInfo(pid)
			pids[pid] = info
		}
		if class == appFrameClass {
			// UWP 的顶层框架属于 ApplicationFrameHost；真正应用在子窗口里。
			if child := enumChild(hwnd); child != 0 {
				childInfo, seen := pids[child]
				if !seen {
					childInfo = processInfo(child)
					pids[child] = childInfo
				}
				if childInfo.path != "" || childInfo.aumid != "" {
					info = childInfo
				}
			}
		}
		if info.path == "" && info.aumid == "" {
			return 1
		}

		id := appID(info.path, info.aumid)
		if id == "" {
			return 1
		}
		win := Window{
			Handle:     hwnd,
			Title:      title,
			Minimized:  isIconic(hwnd),
			Foreground: hwnd == foreground,
		}
		if i, exists := index[id]; exists {
			apps[i].Windows = append(apps[i].Windows, win)
			return 1
		}
		index[id] = len(apps)
		apps = append(apps, App{
			ID:      id,
			Name:    appName(title, info.path),
			Path:    info.path,
			AUMID:   info.aumid,
			Windows: []Window{win},
		})
		return 1
	})
	procEnumWindows.Call(cb, 0)
	return apps
}

// Activate 切换应用：目标已经在最前且未最小化时最小化它，否则恢复并置前。
func Activate(app App) {
	top, ok := app.Top()
	if !ok || top.Handle == 0 {
		return
	}
	if top.Handle == getForegroundWindow() && !isIconic(top.Handle) {
		procShowWindow.Call(top.Handle, swMinimize)
		return
	}
	focusWindow(top.Handle)
}

// MinimizeWindow 最小化单个窗口，供 Dock 的吸入动画使用。
func MinimizeWindow(hwnd uintptr) {
	if hwnd != 0 {
		procShowWindow.Call(hwnd, swMinimize)
	}
}

// State 实时查询窗口的最小化与前台状态。
// 枚举结果最多滞后一个轮询周期，点击瞬间要用它判断该播哪种动画。
func State(hwnd uintptr) (minimized, foreground bool) {
	if hwnd == 0 {
		return false, false
	}
	return isIconic(hwnd), hwnd == getForegroundWindow()
}

// Bounds 返回窗口在屏幕上的矩形，单位物理像素。
func Bounds(hwnd uintptr) (x, y, w, h int32, ok bool) {
	if hwnd == 0 {
		return 0, 0, 0, 0, false
	}
	var r winRect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ret == 0 {
		return 0, 0, 0, 0, false
	}
	w, h = r.Right-r.Left, r.Bottom-r.Top
	if w <= 0 || h <= 0 {
		return 0, 0, 0, 0, false
	}
	return r.Left, r.Top, w, h, true
}

// dwmwaTransitionsForcedDisabled 关掉某个窗口的 DWM 过渡动画。
// 系统自带的最小化/恢复动画会和吸入动画各播各的，因此在动画期间
// 临时关掉，播完再还回去。
const dwmwaTransitionsForcedDisabled = 3

// WithoutTransitions 在 fn 执行期间关掉 hwnd 的 DWM 过渡动画，
// 之后异步还回去（动画要一段时间才真正结束，立刻还会让它又播起来）。
func WithoutTransitions(hwnd uintptr, fn func()) {
	if hwnd == 0 {
		if fn != nil {
			fn()
		}
		return
	}
	setTransitions(hwnd, true)
	if fn != nil {
		fn()
	}
	go func() {
		time.Sleep(600 * time.Millisecond)
		setTransitions(hwnd, false)
	}()
}

func setTransitions(hwnd uintptr, disabled bool) {
	var v int32
	if disabled {
		v = 1
	}
	_, _, _ = procDwmSetWindowAttribute.Call(
		hwnd,
		dwmwaTransitionsForcedDisabled,
		uintptr(unsafe.Pointer(&v)),
		uintptr(unsafe.Sizeof(v)),
	)
}

// Close 向应用的所有顶层窗口发送 WM_CLOSE，与任务栏的关闭行为一致。
func Close(app App) {
	for _, win := range app.Windows {
		if win.Handle != 0 {
			procPostMessageW.Call(win.Handle, wmClose, 0, 0)
		}
	}
}

// Quit 终止 path 对应的所有进程。托盘应用往往没有可见主窗口，
// WM_CLOSE 无处可发，右键「退出」只能落到进程上。
func Quit(path string) error {
	target := strings.ToLower(filepath.Clean(strings.TrimSpace(path)))
	if target == "" || target == "." {
		return errors.New("appwin: quit: empty path")
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	found := false
	err = windows.Process32First(snap, &entry)
	for err == nil {
		if pid := entry.ProcessID; pid != 0 && pid != uint32(os.Getpid()) {
			if quitProcess(pid, target) {
				found = true
			}
		}
		err = windows.Process32Next(snap, &entry)
	}
	if !found {
		return fmt.Errorf("appwin: quit: no running process at %q", path)
	}
	return nil
}

// quitProcess 在进程的可执行路径与 target 一致时终止它。
func quitProcess(pid uint32, target string) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if r, _ := queryProcessImageName(h, &buf, &size); r == 0 || size == 0 {
		return false
	}
	got := strings.ToLower(filepath.Clean(windows.UTF16ToString(buf[:size])))
	if got != target {
		return false
	}
	_ = windows.TerminateProcess(h, 0)
	return true
}

// Launch 启动应用或打开新窗口。aumid 非空时优先走 AppsFolder 激活。
func Launch(path, aumid string) error {
	target := strings.TrimSpace(path)
	if a := strings.TrimSpace(aumid); a != "" {
		target = `shell:AppsFolder\` + a
	}
	if target == "" {
		return errors.New("appwin: launch: empty target")
	}
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	ret, _, _ := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0, 0, swShowNormal)
	if ret <= 32 {
		return errors.New("appwin: ShellExecute failed for " + target)
	}
	return nil
}

// IconPath 返回 Shell.FileIcon 可用的图标来源。
func IconPath(path, aumid string) string {
	if a := strings.TrimSpace(aumid); a != "" {
		return `shell:AppsFolder\` + a
	}
	return strings.TrimSpace(path)
}

// RecycleBinItems 返回回收站中的项目数，用于切换空/满图标。
func RecycleBinItems() int64 {
	var info struct {
		Size  uint32
		_     uint32
		Bytes int64
		Items int64
	}
	info.Size = uint32(unsafe.Sizeof(info))
	ret, _, _ := procSHQueryRecycleBinW.Call(0, uintptr(unsafe.Pointer(&info)))
	if int32(ret) < 0 {
		return 0
	}
	return info.Items
}

// OpenRecycleBin 打开回收站窗口。
func OpenRecycleBin() error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(`shell:RecycleBinFolder`)
	if err != nil {
		return err
	}
	ret, _, _ := procShellExecuteW.Call(0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0, 0, swShowNormal)
	if ret <= 32 {
		return errors.New("appwin: open recycle bin failed")
	}
	return nil
}

type procInfo struct {
	path  string
	aumid string
}

func processInfo(pid uint32) procInfo {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return procInfo{}
	}
	defer windows.CloseHandle(h)

	var info procInfo
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if r, _ := queryProcessImageName(h, &buf, &size); r != 0 && size > 0 {
		info.path = windows.UTF16ToString(buf[:size])
	}

	var aumid [512]uint16
	n := uint32(len(aumid))
	hr, _, _ := procGetApplicationUserModel.Call(uintptr(h), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&aumid[0])))
	if int32(hr) >= 0 && n > 1 {
		info.aumid = windows.UTF16ToString(aumid[:n])
	}
	return info
}

// queryProcessImageName 用可变长度缓冲调用 QueryFullProcessImageNameW。
func queryProcessImageName(h windows.Handle, buf *[]uint16, size *uint32) (uintptr, error) {
	r, _, err := procQueryFullProcessImageName.Call(uintptr(h), 0,
		uintptr(unsafe.Pointer(&(*buf)[0])),
		uintptr(unsafe.Pointer(size)))
	return r, err
}

func appID(path, aumid string) string {
	if a := strings.TrimSpace(aumid); a != "" {
		return "aumid:" + strings.ToLower(a)
	}
	p := strings.TrimSpace(path)
	if p == "" {
		return ""
	}
	return "path:" + strings.ToLower(filepath.Clean(p))
}

func appName(title, path string) string {
	if t := strings.TrimSpace(title); t != "" {
		return t
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func focusWindow(hwnd uintptr) {
	if isIconic(hwnd) {
		procShowWindow.Call(hwnd, swRestore)
	}
	if fg := getForegroundWindow(); fg != 0 && fg != hwnd {
		fgThread, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
		myThread, _, _ := procGetCurrentThreadId.Call()
		if fgThread != 0 && fgThread != myThread {
			procAttachThreadInput.Call(myThread, fgThread, 1)
			defer procAttachThreadInput.Call(myThread, fgThread, 0)
		}
	}
	procBringWindowToTop.Call(hwnd)
	procSetForegroundWindow.Call(hwnd)
}

func getForegroundWindow() uintptr {
	r, _, _ := procGetForegroundWindow.Call()
	return r
}

func getWindow(hwnd uintptr, cmd uintptr) uintptr {
	r, _, _ := procGetWindow.Call(hwnd, cmd)
	return r
}

func windowLong(hwnd uintptr, index uintptr) uintptr {
	r, _, _ := procGetWindowLongPtrW.Call(hwnd, index)
	return r
}

func windowText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func className(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func windowPID(hwnd uintptr) uint32 {
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid
}

func isWindowVisible(hwnd uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

func isIconic(hwnd uintptr) bool {
	r, _, _ := procIsIconic.Call(hwnd)
	return r != 0
}

func cloaked(hwnd uintptr) bool {
	var value uint32
	ret, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked,
		uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
	return int32(ret) >= 0 && value != 0
}

func emptyRect(hwnd uintptr) bool {
	var r winRect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ret == 0 {
		return true
	}
	return r.Right-r.Left <= 0 || r.Bottom-r.Top <= 0
}
