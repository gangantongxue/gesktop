//go:build !windows || !amd64

package notify

import "errors"

// startPlatform 在非 Windows/amd64 平台没有通知源，弹窗按“没有通知”渲染。
func startPlatform(s *Store) {
	s.publish(nil, StatusUnknown)
}

// removeSystemNotification 在非 Windows/amd64 平台不可用。
func removeSystemNotification(uint32) error { return errors.ErrUnsupported }

// clearSystemNotifications 在非 Windows/amd64 平台不可用。
func clearSystemNotifications() error { return errors.ErrUnsupported }
