//go:build !windows

package desktop

import "github.com/egoist/mygo/ui"

func captureWindowBackdrop(uintptr) (*ui.Bitmap, error) {
	return nil, nil
}
