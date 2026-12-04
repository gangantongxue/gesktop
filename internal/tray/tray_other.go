//go:build !windows

package tray

// List 在非 Windows 平台没有托盘注册表，返回空。
func List() ([]Item, error) { return nil, nil }
