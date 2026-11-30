//go:build !windows

package desktop

import "github.com/egoist/mygo"

func forceBottomMost(*mygo.Window) {}
