//go:build windows

package desktop

import (
	"log/slog"
	"sync"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
)

const bottomMostSubclassID = 0x4745534B // "GESK"

var (
	bottomMostProc  uintptr
	bottomMostOnce  sync.Once
	bottomMostGuard sync.Map // map[uintptr]struct{}
)

// forceBottomMost 用子类化保证壁纸窗口在 z-order 变化后仍沉在普通窗口之下。
// 在 WM_WINDOWPOSCHANGED 中重新 SetWindowPos(HWND_BOTTOM)，用 guard 阻止嵌套调用。
// 这比改写 WM_WINDOWPOSCHANGING 的 WINDOWPOS 多一次 z-order 设置，但避免把
// lParam 直接转成 unsafe.Pointer，静态检查更干净；桌面窗口本身几乎不移动。
func forceBottomMost(win *mygo.Window) {
	if win == nil {
		return
	}
	mygo.RunOnMain(func() {
		bottomMostOnce.Do(func() {
			bottomMostProc = windows.NewCallback(func(hwnd uintptr, message uint32, wParam, lParam, idSubclass, refData uintptr) uintptr {
				switch message {
				case wmWindowPosChanged:
					if _, busy := bottomMostGuard.LoadOrStore(hwnd, struct{}{}); !busy {
						setWindowPos(hwnd, hwndBottom, 0, 0, 0, 0,
							swpNoMove|swpNoSize|swpNoActivate)
						bottomMostGuard.Delete(hwnd)
					}
				case wmNCDestroy:
					procRemoveWindowSubclass.Call(hwnd, bottomMostProc, idSubclass)
				}
				ret, _, _ := procDefSubclassProc.Call(hwnd, uintptr(message), wParam, lParam)
				return ret
			})
		})
		hwnd := win.NativeHandle()
		if hwnd == 0 {
			return
		}
		ret, _, callErr := procSetWindowSubclass.Call(hwnd, bottomMostProc, bottomMostSubclassID, 0)
		if ret == 0 {
			slog.Warn("install bottom-most window subclass", "err", callErr)
		}
	})
}
