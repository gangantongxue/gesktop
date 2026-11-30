//go:build !windows

package desktop

// PrimaryMonitor 在非 Windows 平台返回一个固定屏幕，仅用于保持代码可编译。
func PrimaryMonitor() (Monitor, error) {
	return Monitor{
		Device:  "primary",
		Primary: true,
		Monitor: Rect{Left: 0, Top: 0, Right: 1280, Bottom: 720},
		Work:    Rect{Left: 0, Top: 0, Right: 1280, Bottom: 720},
		DPI:     96,
	}, nil
}
