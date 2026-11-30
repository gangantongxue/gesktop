//go:build windows

package taskbar

import (
	"testing"
	"time"
)

// TestTaskbarEventsSmoke 只验证隐藏窗口、消息循环与信号通道连通，不修改任务栏状态。
func TestTaskbarEventsSmoke(t *testing.T) {
	e := newTaskbarEvents()
	if err := e.Start(); err != nil {
		t.Fatalf("start taskbar events: %v", err)
	}
	defer e.Close()

	procPostMessageW.Call(e.hwnd.Load(), wmAppHideTaskbar, 0, 0)
	select {
	case <-e.Signals():
	case <-time.After(2 * time.Second):
		t.Fatal("hide signal was not delivered")
	}
}
