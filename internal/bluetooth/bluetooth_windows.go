//go:build windows

package bluetooth

import (
	"errors"
	"slices"
	"strings"
	"unsafe"

	"gesktop/internal/radio"

	"golang.org/x/sys/windows"
)

var (
	bthprops = windows.NewLazySystemDLL("bthprops.cpl")

	procBluetoothFindFirstRadio  = bthprops.NewProc("BluetoothFindFirstRadio")
	procBluetoothFindNextRadio   = bthprops.NewProc("BluetoothFindNextRadio")
	procBluetoothFindRadioClose  = bthprops.NewProc("BluetoothFindRadioClose")
	procBluetoothFindFirstDevice = bthprops.NewProc("BluetoothFindFirstDevice")
	procBluetoothFindNextDevice  = bthprops.NewProc("BluetoothFindNextDevice")
	procBluetoothFindDeviceClose = bthprops.NewProc("BluetoothFindDeviceClose")
)

type bluetoothFindRadioParams struct {
	Size uint32
}

type bluetoothDeviceSearchParams struct {
	Size                uint32
	ReturnAuthenticated int32
	ReturnRemembered    int32
	ReturnUnknown       int32
	ReturnConnected     int32
	IssueInquiry        int32
	TimeoutMultiplier   uint8
	_                   [7]byte
	Radio               uintptr
}

type systemTime struct {
	Year, Month, DayOfWeek, Day, Hour, Minute, Second, Milliseconds uint16
}

type bluetoothDeviceInfo struct {
	Size          uint32
	_             uint32
	Address       uint64
	ClassOfDevice uint32
	Connected     int32
	Remembered    int32
	Authenticated int32
	LastSeen      systemTime
	LastUsed      systemTime
	Name          [248]uint16
}

// State 查询蓝牙无线电是否存在以及是否开启。
// 调用方应在 goroutine 中运行。
func State() (enabled, present bool, err error) {
	return radio.State(radio.KindBluetooth)
}

// SetEnabled 打开或关闭蓝牙无线电。
// 调用方应在 goroutine 中运行。
func SetEnabled(enabled bool) error {
	err := radio.SetEnabled(radio.KindBluetooth, enabled)
	switch {
	case errors.Is(err, radio.ErrDenied):
		return errors.New("系统未允许应用控制蓝牙开关，请在设置中允许")
	case errors.Is(err, radio.ErrUnavailable):
		return errors.New("未检测到蓝牙适配器")
	default:
		return err
	}
}

// Devices 返回已配对/已记住的蓝牙设备。
// 调用方应在 goroutine 中运行；不做无线电发现。
func Devices() ([]Device, error) {
	params := bluetoothFindRadioParams{Size: uint32(unsafe.Sizeof(bluetoothFindRadioParams{}))}
	var findRadio uintptr
	var radioHandle uintptr
	r0, _, _ := procBluetoothFindFirstRadio.Call(
		uintptr(unsafe.Pointer(&params)),
		uintptr(unsafe.Pointer(&radioHandle)),
	)
	if r0 == 0 {
		return nil, nil
	}
	findRadio = r0
	defer func() {
		if findRadio != 0 {
			procBluetoothFindRadioClose.Call(findRadio)
		}
	}()
	if radioHandle == 0 {
		return nil, nil
	}
	defer windows.CloseHandle(windows.Handle(radioHandle))

	search := bluetoothDeviceSearchParams{
		Size:                uint32(unsafe.Sizeof(bluetoothDeviceSearchParams{})),
		ReturnAuthenticated: 1,
		ReturnRemembered:    1,
		ReturnConnected:     1,
		ReturnUnknown:       0,
		IssueInquiry:        0,
		TimeoutMultiplier:   1,
		Radio:               radioHandle,
	}
	var info bluetoothDeviceInfo
	info.Size = uint32(unsafe.Sizeof(info))
	handle, _, _ := procBluetoothFindFirstDevice.Call(
		uintptr(unsafe.Pointer(&search)),
		uintptr(unsafe.Pointer(&info)),
	)
	if handle == 0 {
		return nil, nil
	}
	defer procBluetoothFindDeviceClose.Call(handle)

	var devices []Device
	for {
		name := utf16String(info.Name[:])
		if name != "" {
			devices = append(devices, Device{
				Name:       name,
				Connected:  info.Connected != 0,
				Remembered: info.Remembered != 0,
			})
		}
		info.Size = uint32(unsafe.Sizeof(info))
		ok, _, _ := procBluetoothFindNextDevice.Call(handle, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			break
		}
	}
	slices.SortFunc(devices, func(a, b Device) int {
		switch {
		case a.Connected != b.Connected:
			if a.Connected {
				return -1
			}
			return 1
		default:
			return strings.Compare(a.Name, b.Name)
		}
	})
	return devices, nil
}

func utf16String(buf []uint16) string {
	for i, v := range buf {
		if v == 0 {
			return windows.UTF16ToString(buf[:i])
		}
	}
	return windows.UTF16ToString(buf)
}
