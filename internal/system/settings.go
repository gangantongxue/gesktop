// Package system 封装打开 Windows 系统设置页等操作。
package system

// OpenSettings 打开指定的 Windows 设置页面。page 为语义名，如 wifi、bluetooth。
func OpenSettings(page string) error { return openSettings(page) }
