//go:build windows

package system

import (
	"errors"
	"fmt"
	"runtime"

	win32 "github.com/deploymenttheory/go-bindings-win32/bindings/runtime/win32"
	"github.com/deploymenttheory/go-bindings-win32/bindings/win32/system/com"
	shell "github.com/deploymenttheory/go-bindings-win32/bindings/win32/ui/shell"
)

// clsidApplicationActivationManager 是 CLSID_ApplicationActivationManager（shobjidl.idl）。
var clsidApplicationActivationManager = win32.GUID{
	Data1: 0x45ba127d, Data2: 0x10a8, Data3: 0x46ea,
	Data4: [8]byte{0x8a, 0xb7, 0x56, 0xea, 0x90, 0x78, 0x94, 0x3c},
}

// rpcEChangedMode 表示线程已在别的 COM apartment 中初始化，沿用现状即可。
const rpcEChangedMode = 0x80010106

// LaunchApp 通过 IApplicationActivationManager 按 AUMID 启动源应用，
// 用于通知点击跳转。只能启动到应用本身；系统 API 不暴露原通知的激活参数，
// 无法还原深链接。aumid 为空或激活失败时返回错误。
func LaunchApp(aumid string) error {
	if aumid == "" {
		return errors.New("空的 AUMID，无法跳转")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// 线程没有 COM 时初始化为 STA；已在别的 apartment 中则直接使用。
	if err := com.CoInitialize(); err != nil {
		var hr win32.HRESULT
		if !(errors.As(err, &hr) && uint32(hr) == rpcEChangedMode) {
			return fmt.Errorf("COM 初始化: %w", err)
		}
	}

	var unk *win32.IUnknown
	if err := com.CoCreateInstance(
		&clsidApplicationActivationManager, nil, com.CLSCTX_INPROC_SERVER,
		&shell.IID_IApplicationActivationManager, &unk,
	); err != nil {
		return fmt.Errorf("创建 ApplicationActivationManager: %w", err)
	}
	defer unk.Release()

	var pid uint32
	manager := win32.Cast[shell.IApplicationActivationManager](unk)
	if err := manager.ActivateApplication(aumid, "", 0, &pid); err != nil {
		return fmt.Errorf("激活 %s: %w", aumid, err)
	}
	return nil
}
