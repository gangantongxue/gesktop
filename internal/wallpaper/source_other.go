//go:build !windows

package wallpaper

import "errors"

// displayMaxSide 在非 Windows 平台没有屏幕尺寸信息，交由调用方显式设置。
func displayMaxSide() int { return 0 }

// readSettings 让非 Windows 平台也能编译和测试纯解析逻辑。
func readSettings() (settings, error) {
	return settings{}, errors.New("wallpaper: 仅支持 Windows 桌面背景")
}
