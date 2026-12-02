//go:build !windows

package system

import "errors"

// LaunchApp 在非 Windows 平台不可用。
func LaunchApp(string) error { return errors.ErrUnsupported }
