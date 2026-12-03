//go:build windows

package taskbar

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	swHide            = 0
	swShow            = 5
	maxTaskbarWindows = 64

	absAutoHide = 0x00000001

	abmGetState = 4
	abmSetState = 10

	spiSetWorkArea = 0x002F
	spifSendChange = 0x0002

	monitorInfoPrimary = 0x00000001
	mdtEffectiveDPI    = 0
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	shell32          = windows.NewLazySystemDLL("shell32.dll")
	shcore           = windows.NewLazySystemDLL("shcore.dll")
	procFindWindow   = user32.NewProc("FindWindowW")
	procFindWindowEx = user32.NewProc("FindWindowExW")
	procIsWindow     = user32.NewProc("IsWindow")
	procIsVisible    = user32.NewProc("IsWindowVisible")
	procShowWindow   = user32.NewProc("ShowWindow")

	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procSystemParameters    = user32.NewProc("SystemParametersInfoW")
	procSHAppBarMessage     = shell32.NewProc("SHAppBarMessage")
	procGetDpiForMonitor    = shcore.NewProc("GetDpiForMonitor")
)

// rect 与 Win32 RECT 布局一致。
type rect struct {
	Left, Top, Right, Bottom int32
}

// monitorInfoEx 与 MONITORINFOEXW 布局一致。
type monitorInfoEx struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
	Device  [32]uint16
}

// appBarData 与 APPBARDATA 布局一致。字段顺序不能调整。
type appBarData struct {
	Size        uint32
	Hwnd        uintptr
	CallbackMsg uint32
	Edge        uint32
	RC          rect
	LParam      uintptr
}

type windowsManager struct{}

func newPlatformManager() Manager { return windowsManager{} }

func (windowsManager) Snapshot() (Snapshot, error) {
	areas, err := enumerateMonitors()
	if err != nil {
		return Snapshot{}, fmt.Errorf("enumerate monitors: %w", err)
	}
	s := Snapshot{
		Version:       stateVersion,
		Mode:          modeWindow,
		AutoHideState: autoHideState(),
		WorkAreas:     areas,
	}
	if snap, snapErr := snapshotSnapUI(); snapErr != nil {
		slog.Warn("snapshot Windows Snap UI settings", "err", snapErr)
	} else {
		s.SnapUI = snap
	}
	if h := findWindow(primaryTaskbarClass); h != 0 {
		s.Taskbar.Primary = WindowState{Handle: uint64(h), Visible: isWindowVisible(h)}
	}
	for _, h := range findSecondaryTaskbars() {
		s.Taskbar.Secondary = append(s.Taskbar.Secondary, WindowState{
			Handle:  uint64(h),
			Visible: isWindowVisible(h),
		})
	}
	return s, nil
}

// Hide 隐藏所有任务栏，并确保主屏底部工作区填满。
// 主路径先关闭 Explorer 的 auto-hide，再用 SW_HIDE 硬隐藏任务栏窗口：
// auto-hide 会在鼠标触底时重新显示任务栏，单靠 SW_HIDE 无法阻止。
// 工作区由程序用 SPI 维护；旧状态文件仍按 auto-hide 策略处理。
func (windowsManager) Hide(s *Snapshot) (bool, error) {
	changed := false

	if s.SnapUI != nil {
		// 这个设置失败不影响任务栏/桌面启动；记录日志后继续。
		if err := applySnapUI(); err != nil {
			slog.Warn("disable Windows Snap layouts", "err", err)
		}
	}

	if s.Mode == modeWindow {
		if !disableAutoHide() {
			slog.Warn("taskbar manager: clear ABS_AUTOHIDE failed; bottom edge may still reveal the taskbar")
		}
	}

	if s.Mode == modeAutoHide {
		// 兼容旧状态文件：旧策略依赖 Explorer 的 auto-hide。
		current := autoHideState()
		if current&absAutoHide == 0 {
			if !setAutoHideState(current | absAutoHide) {
				slog.Warn("taskbar manager: ABM_SETSTATE(ABS_AUTOHIDE) failed, fallback to SPI work area")
				s.Mode = modeSPI
				changed = true
			}
		}
	}

	if hideTaskbars(s) {
		changed = true
	}

	if s.Mode == modeAutoHide {
		filled := waitPrimaryBottomFilled(350 * time.Millisecond)
		// Explorer 在应用 auto-hide 状态时可能重新显示任务栏（通常只留 2px
		// 触发边）；等工作区稳定后再隐藏一次，避免启动阶段留下可见窗口。
		if hideTaskbars(s) {
			changed = true
		}
		if !filled {
			slog.Warn("taskbar manager: auto-hide did not fill the work area, fallback to SPI work area")
			s.Mode = modeSPI
			changed = true
		}
	} else if s.Mode == modeWindow {
		// 清除 auto-hide 时 Explorer 可能正把任务栏滑回屏幕，稍后再隐藏一次。
		if hideTaskbars(s) {
			changed = true
		}
	}

	if usesSPIWorkArea(s.Mode) {
		// 只补底部，不改顶部：AppBar 的 32px 预留必须保留，
		// 否则每次 guard recheck（启动阶段任务栏底边可能短暂未填满）都会把顶栏工作区抹掉。
		if err := applyBottomPrimaryWorkArea(); err != nil {
			return changed, fmt.Errorf("apply SPI work area: %w", err)
		}
	}

	return changed, nil
}

func (windowsManager) Restore(s Snapshot) error {
	var errs []error

	// 原 auto-hide 开启时不强制显示，交给 Explorer 的 auto-hide 管理。
	show := s.Mode == modeLegacy || s.AutoHideState&absAutoHide == 0
	if s.Mode == modeWindow {
		// 新模式下任务栏是程序主动 SW_HIDE 的，退出时必须按原可见性显式恢复；
		// 仅恢复 auto-hide 设置不一定能把已隐藏的窗口重新显示出来。
		show = true
	}
	if s.Taskbar.Primary.Visible && show {
		if h := uintptr(s.Taskbar.Primary.Handle); h != 0 && isWindow(h) {
			showWindow(h, swShow)
		}
	}
	for _, state := range s.Taskbar.Secondary {
		if state.Handle == 0 || !state.Visible || !show {
			continue
		}
		if h := uintptr(state.Handle); isWindow(h) {
			showWindow(h, swShow)
		}
	}

	// v1 状态没有修改 auto-hide，不能在这里覆盖用户当前设置。
	if s.Mode != modeLegacy {
		if !setAutoHideState(s.AutoHideState) {
			errs = append(errs, fmt.Errorf("restore ABM_SETSTATE(%d)", s.AutoHideState))
		}
	}

	if usesSPIWorkArea(s.Mode) {
		if err := restorePrimaryWorkArea(s.WorkAreas); err != nil {
			errs = append(errs, err)
		}
	}

	if s.SnapUI != nil {
		if err := restoreSnapUI(s.SnapUI); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// FailSafe 用于状态文件损坏：显示任务栏，把主屏工作区恢复为整屏。
// 此时无法知道用户原来的 auto-hide，只能保持当前值。
func (windowsManager) FailSafe() error {
	var errs []error

	if h := findWindow(primaryTaskbarClass); h != 0 {
		showWindow(h, swShow)
	}
	for _, h := range findSecondaryTaskbars() {
		showWindow(h, swShow)
	}

	areas, err := enumerateMonitors()
	if err != nil {
		errs = append(errs, fmt.Errorf("enumerate monitors: %w", err))
		return errors.Join(errs...)
	}
	if primary, ok := primaryArea(areas); ok {
		if err := setPrimaryWorkArea(primary.Monitor, true); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func autoHideState() uint32 {
	abd := appBarData{Size: uint32(unsafe.Sizeof(appBarData{}))}
	ret, _, _ := procSHAppBarMessage.Call(abmGetState, uintptr(unsafe.Pointer(&abd)))
	return uint32(ret)
}

func setAutoHideState(state uint32) bool {
	abd := appBarData{
		Size:   uint32(unsafe.Sizeof(appBarData{})),
		LParam: uintptr(state),
	}
	ret, _, _ := procSHAppBarMessage.Call(abmSetState, uintptr(unsafe.Pointer(&abd)))
	return ret != 0
}

// disableAutoHide 在运行期间清除 ABS_AUTOHIDE。
// auto-hide 会让 Explorer 在鼠标触底时重新显示任务栏，单靠 SW_HIDE 无法阻止。
// 返回 false 表示系统拒绝修改；此时隐藏继续，但悬停唤出可能仍会发生。
func disableAutoHide() bool {
	current := autoHideState()
	if current&absAutoHide == 0 {
		return true
	}
	if !setAutoHideState(current &^ absAutoHide) {
		return false
	}
	// 等 Explorer 应用设置，避免紧接着的 SW_HIDE 与唤出动画竞争。
	deadline := time.Now().Add(300 * time.Millisecond)
	for {
		if autoHideState()&absAutoHide == 0 {
			return true
		}
		if time.Until(deadline) <= 0 {
			return false
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func hideTaskbars(s *Snapshot) bool {
	changed := false

	if h := findWindow(primaryTaskbarClass); h != 0 {
		if s.Taskbar.Primary.Handle != uint64(h) {
			// Explorer 重建任务栏会产生新句柄；恢复意图必须沿用启动前的可见状态，
			// 否则原本隐藏的任务栏会在重启后被误恢复成可见。
			s.Taskbar.Primary = WindowState{Handle: uint64(h), Visible: preserveVisibility(*s, isWindowVisible(h))}
			changed = true
		}
		hideWindow(h)
	}

	for _, h := range findSecondaryTaskbars() {
		if indexSecondary(s.Taskbar.Secondary, h) < 0 {
			s.Taskbar.Secondary = append(s.Taskbar.Secondary, WindowState{
				Handle:  uint64(h),
				Visible: preserveVisibility(*s, isWindowVisible(h)),
			})
			changed = true
		}
		hideWindow(h)
	}

	return changed
}

func hideWindow(h uintptr) {
	if h == 0 || !isWindow(h) || !isWindowVisible(h) {
		return
	}
	showWindow(h, swHide)
}

func waitPrimaryBottomFilled(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for {
		areas, err := enumerateMonitors()
		if err == nil {
			if primary, ok := primaryArea(areas); ok && primary.Work.Bottom == primary.Monitor.Bottom {
				return true
			}
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func applyFullPrimaryWorkArea() error {
	areas, err := enumerateMonitors()
	if err != nil {
		return fmt.Errorf("enumerate monitors: %w", err)
	}
	primary, ok := primaryArea(areas)
	if !ok {
		return errors.New("no primary monitor")
	}
	if primary.Work == primary.Monitor {
		return nil
	}
	return setPrimaryWorkArea(primary.Monitor, false)
}

// applyBottomPrimaryWorkArea 把主屏工作区底部补到显示器底边，同时保留当前顶部值。
// AppBar 在顶部预留 32 DIP，整屏写入会把这段预留抹掉，所以不能复用 applyFullPrimaryWorkArea。
func applyBottomPrimaryWorkArea() error {
	areas, err := enumerateMonitors()
	if err != nil {
		return fmt.Errorf("enumerate monitors: %w", err)
	}
	primary, ok := primaryArea(areas)
	if !ok {
		return errors.New("no primary monitor")
	}
	if primary.Work.Bottom == primary.Monitor.Bottom {
		return nil
	}
	r := primary.Work
	r.Bottom = primary.Monitor.Bottom
	return setPrimaryWorkArea(r, false)
}

func applyTopPrimaryWorkArea(topPx int32) error {
	areas, err := enumerateMonitors()
	if err != nil {
		return fmt.Errorf("enumerate monitors: %w", err)
	}
	primary, ok := primaryArea(areas)
	if !ok {
		return errors.New("no primary monitor")
	}
	r := primary.Monitor
	if topPx > r.Top && topPx < r.Bottom {
		r.Top = topPx
	}
	// 已经是目标工作区时不再重复写入，避免 SPI 与 AppBar 回调互相触发。
	if primary.Work == r {
		return nil
	}
	return setPrimaryWorkArea(r, false)
}

func restorePrimaryWorkArea(areas []MonitorWorkArea) error {
	primary, ok := primaryArea(areas)
	if !ok {
		return errors.New("no primary monitor in saved work areas")
	}
	return setPrimaryWorkArea(primary.Work, true)
}

func setPrimaryWorkArea(r Rect, sendChange bool) error {
	native := rect{Left: r.Left, Top: r.Top, Right: r.Right, Bottom: r.Bottom}
	var flags uintptr
	if sendChange {
		flags = spifSendChange
	}
	ret, _, callErr := procSystemParameters.Call(
		spiSetWorkArea,
		0,
		uintptr(unsafe.Pointer(&native)),
		flags,
	)
	if ret == 0 {
		return fmt.Errorf("SPI_SETWORKAREA %s: %w", r, callErr)
	}
	return nil
}

func enumerateMonitors() ([]MonitorWorkArea, error) {
	monitorEnumOnce.Do(func() {
		monitorEnumProc = windows.NewCallback(func(hMonitor, _ uintptr, _ uintptr, _ uintptr) uintptr {
			var info monitorInfoEx
			info.Size = uint32(unsafe.Sizeof(info))
			if ret, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&info))); ret == 0 {
				return 1
			}
			monitorEnumAreas = append(monitorEnumAreas, MonitorWorkArea{
				Device:  windows.UTF16ToString(info.Device[:]),
				Primary: info.Flags&monitorInfoPrimary != 0,
				Work: Rect{
					Left: info.Work.Left, Top: info.Work.Top,
					Right: info.Work.Right, Bottom: info.Work.Bottom,
				},
				Monitor: Rect{
					Left: info.Monitor.Left, Top: info.Monitor.Top,
					Right: info.Monitor.Right, Bottom: info.Monitor.Bottom,
				},
				DPI: monitorDPI(hMonitor),
			})
			return 1
		})
	})

	// NewCallback 的槽位不会被释放，回调只能创建一次；反复创建会在长时间运行后耗尽。
	monitorEnumMu.Lock()
	defer monitorEnumMu.Unlock()
	monitorEnumAreas = monitorEnumAreas[:0]
	ret, _, callErr := procEnumDisplayMonitors.Call(0, 0, monitorEnumProc, 0)
	if ret == 0 {
		monitorEnumAreas = monitorEnumAreas[:0]
		return nil, fmt.Errorf("EnumDisplayMonitors: %w", callErr)
	}
	areas := append([]MonitorWorkArea(nil), monitorEnumAreas...)
	monitorEnumAreas = monitorEnumAreas[:0]
	return areas, nil
}

var (
	monitorEnumOnce  sync.Once
	monitorEnumProc  uintptr
	monitorEnumMu    sync.Mutex
	monitorEnumAreas []MonitorWorkArea
)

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

func primaryArea(areas []MonitorWorkArea) (MonitorWorkArea, bool) {
	for _, area := range areas {
		if area.Primary {
			return area, true
		}
	}
	for _, area := range areas {
		if area.Monitor.Left == 0 && area.Monitor.Top == 0 {
			return area, true
		}
	}
	return MonitorWorkArea{}, false
}

func findWindow(class string) uintptr {
	name := windows.StringToUTF16Ptr(class)
	h, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(name)), 0)
	runtime.KeepAlive(name)
	return h
}

func findSecondaryTaskbars() []uintptr {
	var handles []uintptr
	var after uintptr
	for range maxTaskbarWindows {
		name := windows.StringToUTF16Ptr(secondaryTaskbarClass)
		h, _, _ := procFindWindowEx.Call(0, after, uintptr(unsafe.Pointer(name)), 0)
		runtime.KeepAlive(name)
		if h == 0 {
			return handles
		}
		handles = append(handles, h)
		after = h
	}
	return handles
}

func isWindow(h uintptr) bool {
	ret, _, _ := procIsWindow.Call(h)
	return ret != 0
}

func isWindowVisible(h uintptr) bool {
	visible, _, _ := procIsVisible.Call(h)
	return visible != 0
}

func showWindow(h uintptr, command uintptr) {
	// ShowWindow 的返回值表示调用前是否可见，不能用来判断调用失败。
	procShowWindow.Call(h, command)
}

// preserveVisibility 对新出现的任务栏窗口沿用启动前的可见意图。
// 只有启动时尚未记录任何任务栏时，才使用当前可见性作为基线。
func preserveVisibility(s Snapshot, current bool) bool {
	if s.Taskbar.Primary.Handle != 0 {
		return s.Taskbar.Primary.Visible
	}
	if len(s.Taskbar.Secondary) > 0 {
		return s.Taskbar.Secondary[0].Visible
	}
	return current
}

func indexSecondary(states []WindowState, handle uintptr) int {
	for i, state := range states {
		if state.Handle == uint64(handle) {
			return i
		}
	}
	return -1
}
