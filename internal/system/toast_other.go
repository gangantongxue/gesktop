//go:build !windows

package system

import "errors"

// SuppressNotificationBanners 在非 Windows 平台不可用。
func SuppressNotificationBanners(string) (bool, error) { return false, errors.ErrUnsupported }

// RestoreNotificationBanners 在非 Windows 平台不可用。
func RestoreNotificationBanners(string) error { return errors.ErrUnsupported }
