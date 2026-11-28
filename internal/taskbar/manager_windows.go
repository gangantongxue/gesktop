//go:build windows

package taskbar

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	primaryTaskbarClass   = "Shell_TrayWnd"
	secondaryTaskbarClass = "Shell_SecondaryTrayWnd"
	swHide                = 0
	swShow                = 5
	maxTaskbarWindows     = 64
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procFindWindow   = user32.NewProc("FindWindowW")
	procFindWindowEx = user32.NewProc("FindWindowExW")
	procIsWindow     = user32.NewProc("IsWindow")
	procIsVisible    = user32.NewProc("IsWindowVisible")
	procShowWindow   = user32.NewProc("ShowWindow")
)

type windowsManager struct{}

func newPlatformManager() Manager { return windowsManager{} }

func (windowsManager) Snapshot() (Snapshot, error) {
	s := Snapshot{Version: stateVersion}
	if h := findWindow(primaryTaskbarClass); h != 0 {
		s.Primary = WindowState{Handle: uint64(h), Visible: isWindowVisible(h)}
	}
	for _, h := range findSecondaryTaskbars() {
		s.Secondary = append(s.Secondary, WindowState{Handle: uint64(h), Visible: isWindowVisible(h)})
	}
	return s, nil
}

func (windowsManager) Hide(s *Snapshot) (bool, error) {
	changed := false

	if h := findWindow(primaryTaskbarClass); h != 0 {
		if s.Primary.Handle != uint64(h) {
			// Explorer 重建任务栏会产生新句柄；恢复意图必须沿用启动前的可见状态，
			// 否则原本隐藏的任务栏会在重启后被误恢复成可见。
			s.Primary = WindowState{Handle: uint64(h), Visible: preserveVisibility(*s, isWindowVisible(h))}
			changed = true
		}
		showWindow(h, swHide)
	}

	for _, h := range findSecondaryTaskbars() {
		if indexSecondary(s.Secondary, h) < 0 {
			s.Secondary = append(s.Secondary, WindowState{
				Handle:  uint64(h),
				Visible: preserveVisibility(*s, isWindowVisible(h)),
			})
			changed = true
		}
		showWindow(h, swHide)
	}

	return changed, nil
}

func (windowsManager) Restore(s Snapshot) error {
	var errs []error

	if s.Primary.Handle != 0 && s.Primary.Visible {
		if h := uintptr(s.Primary.Handle); isWindow(h) {
			showWindow(h, swShow)
		}
	}
	for _, state := range s.Secondary {
		if state.Handle == 0 || !state.Visible {
			continue
		}
		if h := uintptr(state.Handle); isWindow(h) {
			showWindow(h, swShow)
		}
	}

	return errors.Join(errs...)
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
	visible, _, _ := procIsWindow.Call(h)
	return visible != 0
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
	if s.Primary.Handle != 0 {
		return s.Primary.Visible
	}
	if len(s.Secondary) > 0 {
		return s.Secondary[0].Visible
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
