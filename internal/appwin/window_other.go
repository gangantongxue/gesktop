//go:build !windows

package appwin

// Apps 在非 Windows 平台暂不支持窗口枚举。
func Apps() []App { return nil }

// Activate 在非 Windows 平台是空实现。
func Activate(app App) {}

// MinimizeWindow 在非 Windows 平台是空实现。
func MinimizeWindow(hwnd uintptr) {}

// State 在非 Windows 平台永远返回未最小化。
func State(hwnd uintptr) (minimized, foreground bool) { return false, false }

// Bounds 在非 Windows 平台返回无效矩形。
func Bounds(hwnd uintptr) (x, y, w, h int32, ok bool) { return 0, 0, 0, 0, false }

// WithoutTransitions 在非 Windows 平台直接执行 fn。
func WithoutTransitions(hwnd uintptr, fn func()) {
	if fn != nil {
		fn()
	}
}

// Close 在非 Windows 平台是空实现。
func Close(app App) {}

// Launch 在非 Windows 平台暂不启动应用。
func Launch(path, aumid string) error { return nil }

// Quit 在非 Windows 平台没有可终止的进程。
func Quit(path string) error { return nil }

// IconPath 在非 Windows 平台直接返回可执行文件路径。
func IconPath(path, aumid string) string { return path }

// RecycleBinItems 在非 Windows 平台没有回收站。
func RecycleBinItems() int64 { return 0 }

// OpenRecycleBin 在非 Windows 平台是空实现。
func OpenRecycleBin() error { return nil }
