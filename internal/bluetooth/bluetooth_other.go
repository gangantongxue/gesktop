//go:build !windows

package bluetooth

import "errors"

// State 在非 Windows 平台不可用。
func State() (enabled, present bool, err error) { return false, false, errors.ErrUnsupported }

// SetEnabled 在非 Windows 平台不可用。
func SetEnabled(bool) error { return errors.ErrUnsupported }

// Devices 在非 Windows 平台不可用。
func Devices() ([]Device, error) { return nil, errors.ErrUnsupported }

// Scan 在非 Windows 平台不可用。
func Scan() ([]Device, error) { return nil, errors.ErrUnsupported }

// Pair 在非 Windows 平台不可用。
func Pair(uint64) error { return errors.ErrUnsupported }

// Unpair 在非 Windows 平台不可用。
func Unpair(uint64) error { return errors.ErrUnsupported }

// Connect 在非 Windows 平台不可用。
func Connect(uint64) error { return errors.ErrUnsupported }

// Disconnect 在非 Windows 平台不可用。
func Disconnect(uint64) error { return errors.ErrUnsupported }
