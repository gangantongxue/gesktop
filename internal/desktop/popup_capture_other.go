//go:build !windows

package desktop

import (
	"errors"

	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
)

func captureContentBackdrop(*mygo.Window, float32, float32) (desktopui.MenuBackdrop, error) {
	return desktopui.MenuBackdrop{}, errors.ErrUnsupported
}
