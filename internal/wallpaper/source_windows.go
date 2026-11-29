//go:build windows

package wallpaper

import (
	"fmt"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// stringValue 读取注册表字符串；缺失或类型不符时按未设置处理。
func stringValue(k registry.Key, name string) string {
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

// displayMaxSide 返回主屏物理像素的最长边，用于把壁纸缩放到实际显示尺寸。
func displayMaxSide() int {
	user32 := windows.NewLazySystemDLL("user32.dll")
	metrics := user32.NewProc("GetSystemMetrics")
	width, _, _ := metrics.Call(0)  // SM_CXSCREEN
	height, _, _ := metrics.Call(1) // SM_CYSCREEN
	return max(int(width), int(height))
}

// readSettings 读取当前用户的桌面背景设置。
func readSettings() (settings, error) {
	desk, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.QUERY_VALUE)
	if err != nil {
		return settings{}, fmt.Errorf("打开桌面注册表项: %w", err)
	}
	defer desk.Close()

	s := settings{
		wallpaper: stringValue(desk, "WallPaper"),
		style:     stringValue(desk, "WallpaperStyle"),
		tile:      stringValue(desk, "TileWallpaper"),
	}
	s.transcoded, _, _ = desk.GetBinaryValue("TranscodedImageCache")

	if colors, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Colors`, registry.QUERY_VALUE); err == nil {
		s.background = stringValue(colors, "Background")
		colors.Close()
	}
	// BackgroundType 在旧系统上可能不存在，此时按图片模式解释。
	if explorer, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\Wallpapers`, registry.QUERY_VALUE); err == nil {
		v, _, _ := explorer.GetIntegerValue("BackgroundType")
		s.backgroundType = uint32(v)
		explorer.Close()
	}
	return s, nil
}
