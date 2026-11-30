//go:build !windows

package desktop

import "github.com/egoist/mygo"

func focusForMenu(*mygo.Window) {}

func watchMenuClicks(uintptr, <-chan struct{}, func()) {}
