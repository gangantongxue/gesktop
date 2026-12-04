//go:build !windows

package desktop

import "github.com/egoist/mygo/ui"

func captureWindowBackdrop(uintptr) (*ui.Bitmap, error) {
	return nil, nil
}

// captureWindowSnapshot 在非 Windows 平台没有窗口快照，返回 nil 让调用方跳过动画。
func captureWindowSnapshot(uintptr) (*ui.Bitmap, error) {
	return nil, nil
}
