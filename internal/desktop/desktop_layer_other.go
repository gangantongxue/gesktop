//go:build !windows

package desktop

import "github.com/egoist/mygo"

// lowerToDesktopLayer 只在 Windows 上需要；其它平台暂时保持空实现。
func lowerToDesktopLayer(*mygo.Window) {}
