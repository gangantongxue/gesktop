//go:build !windows

package taskbar

import "errors"

// taskbarEvents 在非 Windows 平台只提供同样的接口形状，guard 会走 2s 降级路径。
type taskbarEvents struct{}

func newTaskbarEvents() *taskbarEvents { return &taskbarEvents{} }

func (*taskbarEvents) Start() error {
	return errors.New("taskbar events are unavailable on this platform")
}

func (*taskbarEvents) Signals() <-chan struct{} { return nil }

func (*taskbarEvents) Close() {}
