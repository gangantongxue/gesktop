//go:build !windows

package netinfo

import "errors"

// Current 在非 Windows 平台返回空状态。
func Current() State { return State{} }

// Watch 在非 Windows 平台不注册事件。
func Watch(func()) func() { return func() {} }

// ScanWiFi 在非 Windows 平台不可用。
func ScanWiFi() ([]Network, error) { return nil, errors.ErrUnsupported }

// ScanWiFiFresh 在非 Windows 平台不可用。
func ScanWiFiFresh() ([]Network, error) { return nil, errors.ErrUnsupported }

// ConnectWiFi 在非 Windows 平台不可用。
func ConnectWiFi(string, string) error { return errors.ErrUnsupported }

// DisconnectWiFi 在非 Windows 平台不可用。
func DisconnectWiFi() error { return errors.ErrUnsupported }

// SetWiFiEnabled 在非 Windows 平台不可用。
func SetWiFiEnabled(bool) error { return errors.ErrUnsupported }
