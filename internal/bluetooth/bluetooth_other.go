//go:build !windows

package bluetooth

import "errors"

// State 在非 Windows 平台不可用。
func State() (enabled, present bool, err error) { return false, false, errors.ErrUnsupported }

// SetEnabled 在非 Windows 平台不可用。
func SetEnabled(bool) error { return errors.ErrUnsupported }

// Devices 在非 Windows 平台不可用。
func Devices() ([]Device, error) { return nil, errors.ErrUnsupported }
