//go:build windows

package netinfo

import (
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// networkWatch 是当前进程唯一的事件监听器。系统回调只允许一个全局上下文，
// 因此用原子指针把回调路由到它。
var networkWatch atomic.Pointer[networkWatcher]

var (
	ipInterfaceCallback = windows.NewCallback(func(_, _, _ uintptr) uintptr {
		if w := networkWatch.Load(); w != nil {
			w.signal()
		}
		return 0
	})
	wlanNotificationCallback = windows.NewCallback(func(_, _ uintptr) uintptr {
		if w := networkWatch.Load(); w != nil {
			w.signal()
		}
		return 0
	})
)

type networkWatcher struct {
	onChange func()

	events chan struct{}
	done   chan struct{}

	wlanHandle     uintptr
	wlanRegistered bool
	ipHandle       windows.Handle

	closeOnce sync.Once
}

// Watch 注册 IP 接口和 WLAN 通知；网络变化时合并短时间内的连续事件并回调一次。
// 返回的 cancel 可以重复调用。
func Watch(onChange func()) func() {
	w := &networkWatcher{
		onChange: onChange,
		events:   make(chan struct{}, 1),
		done:     make(chan struct{}),
	}

	if client, err := openWLAN(); err == nil {
		w.wlanHandle = client.handle
		r0, _, _ := procWlanRegisterNotification.Call(
			client.handle,
			wlanNotificationSourceACM|wlanNotificationSourceMSM,
			1,
			wlanNotificationCallback,
			0,
			0,
			0,
		)
		if r0 == 0 {
			w.wlanRegistered = true
		} else {
			client.close()
			w.wlanHandle = 0
		}
	}

	if err := windows.NotifyIpInterfaceChange(
		windows.AF_UNSPEC,
		ipInterfaceCallback,
		nil,
		false,
		&w.ipHandle,
	); err != nil {
		w.ipHandle = 0
	}

	networkWatch.Store(w)
	go w.loop()

	return func() { w.close() }
}

func (w *networkWatcher) signal() {
	select {
	case w.events <- struct{}{}:
	default:
	}
}

func (w *networkWatcher) loop() {
	for {
		select {
		case <-w.done:
			return
		case <-w.events:
			// 合并一次变化产生的多个通知，避免连续刷新。
			timer := time.NewTimer(150 * time.Millisecond)
			select {
			case <-timer.C:
			case <-w.done:
				timer.Stop()
				return
			}
			for draining := true; draining; {
				select {
				case <-w.events:
				default:
					draining = false
				}
			}
			w.onChange()
		}
	}
}

func (w *networkWatcher) close() {
	w.closeOnce.Do(func() {
		networkWatch.CompareAndSwap(w, nil)
		close(w.done)

		if w.wlanHandle != 0 {
			if w.wlanRegistered {
				// dwNotifSource=0 注销此前注册的全部通知。
				procWlanRegisterNotification.Call(w.wlanHandle, 0, 1, 0, 0, 0, 0)
			}
			procWlanCloseHandle.Call(w.wlanHandle, 0)
			w.wlanHandle = 0
		}
		if w.ipHandle != 0 {
			_ = windows.CancelMibChangeNotify2(w.ipHandle)
			w.ipHandle = 0
		}
	})
}
