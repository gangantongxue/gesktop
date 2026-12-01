//go:build windows && amd64

package radio

import (
	"errors"
	"fmt"
	"runtime"

	"github.com/deploymenttheory/go-bindings-winrt/bindings/runtime/winrt"
	"github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/devices/radios"
)

// ErrUnavailable 表示设备没有对应的无线电硬件。
var ErrUnavailable = errors.New("radio unavailable")

// ErrDenied 表示系统或用户拒绝了无线电控制权限。
var ErrDenied = errors.New("radio control denied")

// State 查询指定无线电是否存在以及是否开启。
// 调用方应在 goroutine 中运行；本函数会锁定当前 OS 线程并初始化 WinRT。
func State(kind Kind) (enabled, present bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := winrt.Initialize(); err != nil {
		return false, false, err
	}

	statics, err := radios.RadioStatics()
	if err != nil {
		return false, false, err
	}
	defer statics.Release()

	op, err := statics.GetRadiosAsync()
	if err != nil {
		return false, false, err
	}
	view, err := op.Await()
	op.Release()
	if err != nil {
		return false, false, err
	}
	defer view.Release()

	size, err := view.Size()
	if err != nil {
		return false, false, err
	}
	target := radioKind(kind)
	for i := range size {
		item, getErr := view.GetAt(i)
		if getErr != nil {
			continue
		}
		itemKind, kindErr := item.Kind()
		if kindErr != nil {
			item.Release()
			continue
		}
		if itemKind != target {
			item.Release()
			continue
		}
		state, stateErr := item.State()
		item.Release()
		if stateErr != nil {
			return false, true, stateErr
		}
		return state == radios.RadioStateOn, true, nil
	}
	return false, false, nil
}

// SetEnabled 打开或关闭指定无线电。
// 调用方应在 goroutine 中运行；本函数会锁定当前 OS 线程并初始化 WinRT。
func SetEnabled(kind Kind, enabled bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := winrt.Initialize(); err != nil {
		return err
	}

	statics, err := radios.RadioStatics()
	if err != nil {
		return err
	}
	defer statics.Release()

	op, err := statics.GetRadiosAsync()
	if err != nil {
		return err
	}
	view, err := op.Await()
	op.Release()
	if err != nil {
		return err
	}
	defer view.Release()

	size, err := view.Size()
	if err != nil {
		return err
	}
	target := radioKind(kind)
	for i := range size {
		item, getErr := view.GetAt(i)
		if getErr != nil {
			continue
		}
		itemKind, kindErr := item.Kind()
		if kindErr != nil || itemKind != target {
			item.Release()
			continue
		}
		state := radios.RadioStateOff
		if enabled {
			state = radios.RadioStateOn
		}
		stateOp, setErr := item.SetStateAsync(state)
		item.Release()
		if setErr != nil {
			return setErr
		}
		status, awaitErr := stateOp.Await()
		stateOp.Release()
		if awaitErr != nil {
			return awaitErr
		}
		switch status {
		case radios.RadioAccessStatusAllowed, radios.RadioAccessStatusUnspecified:
			return nil
		case radios.RadioAccessStatusDeniedByUser:
			return fmt.Errorf("%w: 用户未允许应用控制无线电", ErrDenied)
		case radios.RadioAccessStatusDeniedBySystem:
			return fmt.Errorf("%w: 系统策略禁止应用控制无线电", ErrDenied)
		default:
			return fmt.Errorf("无线电状态切换失败: %s", status)
		}
	}
	return ErrUnavailable
}

func radioKind(kind Kind) radios.RadioKind {
	if kind == KindBluetooth {
		return radios.RadioKindBluetooth
	}
	return radios.RadioKindWiFi
}
