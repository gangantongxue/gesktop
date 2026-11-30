//go:build windows

package desktop

import (
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	primaryMonitorOnce   sync.Once
	primaryMonitorProc   uintptr
	primaryMonitorMu     sync.Mutex
	primaryMonitorResult Monitor
	primaryMonitorFound  bool
)

// PrimaryMonitor 枚举显示器并返回主屏的物理矩形、工作区与 DPI。
// NewCallback 的槽位不会释放，因此枚举回调只创建一次并复用。
func PrimaryMonitor() (Monitor, error) {
	primaryMonitorOnce.Do(func() {
		primaryMonitorProc = windows.NewCallback(func(hMonitor, _ uintptr, _ uintptr, _ uintptr) uintptr {
			var info monitorInfoEx
			info.Size = uint32(unsafe.Sizeof(info))
			if ret, _, _ := procGetMonitorInfoW.Call(hMonitor, uintptr(unsafe.Pointer(&info))); ret == 0 {
				return 1
			}
			if info.Flags&monitorInfoPrimary == 0 {
				return 1
			}
			primaryMonitorResult = Monitor{
				Device:  windows.UTF16ToString(info.Device[:]),
				Primary: true,
				Monitor: rectFromNative(info.Monitor),
				Work:    rectFromNative(info.Work),
				DPI:     monitorDPI(hMonitor),
			}
			primaryMonitorFound = true
			return 1
		})
	})

	primaryMonitorMu.Lock()
	defer primaryMonitorMu.Unlock()
	primaryMonitorResult = Monitor{}
	primaryMonitorFound = false
	ret, _, callErr := procEnumDisplayMonitors.Call(0, 0, primaryMonitorProc, 0)
	if ret == 0 {
		return Monitor{}, fmt.Errorf("EnumDisplayMonitors: %w", callErr)
	}
	if !primaryMonitorFound {
		return Monitor{}, fmt.Errorf("primary monitor not found")
	}
	return primaryMonitorResult, nil
}
