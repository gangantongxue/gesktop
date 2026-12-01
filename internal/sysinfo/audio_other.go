//go:build !windows

package sysinfo

// SetVolume 在非 Windows 平台为空实现。
func SetVolume(int) {}

// SetMuted 在非 Windows 平台为空实现。
func SetMuted(bool) {}
