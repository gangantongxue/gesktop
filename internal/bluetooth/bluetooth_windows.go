//go:build windows

package bluetooth

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"gesktop/internal/radio"

	"golang.org/x/sys/windows"
)

var (
	bthprops      = windows.NewLazySystemDLL("bthprops.cpl")
	bluetoothApis = windows.NewLazySystemDLL("BluetoothApis.dll")

	procBluetoothFindFirstRadio  = bthprops.NewProc("BluetoothFindFirstRadio")
	procBluetoothFindNextRadio   = bthprops.NewProc("BluetoothFindNextRadio")
	procBluetoothFindRadioClose  = bthprops.NewProc("BluetoothFindRadioClose")
	procBluetoothFindFirstDevice = bthprops.NewProc("BluetoothFindFirstDevice")
	procBluetoothFindNextDevice  = bthprops.NewProc("BluetoothFindNextDevice")
	procBluetoothFindDeviceClose = bthprops.NewProc("BluetoothFindDeviceClose")

	// 配对与连接/断开。
	procBluetoothAuthenticateDeviceEx       = bthprops.NewProc("BluetoothAuthenticateDeviceEx")
	procBluetoothRemoveDevice               = bluetoothApis.NewProc("BluetoothRemoveDevice")
	procBluetoothEnumerateInstalledServices = bluetoothApis.NewProc("BluetoothEnumerateInstalledServices")
	procBluetoothSetServiceState            = bluetoothApis.NewProc("BluetoothSetServiceState")
	procBluetoothGetDeviceInfo              = bluetoothApis.NewProc("BluetoothGetDeviceInfo")
)

// 常见 Win32 错误码，用于把系统返回值映射成面板可读的提示。
const (
	errorSuccess            = 0
	errorMoreData           = 234  // ERROR_MORE_DATA：查询服务数量时的预期返回
	errorNoMoreItems        = 259  // ERROR_NO_MORE_ITEMS：用户取消了系统配对对话框
	errorDeviceNotConnected = 1167 // ERROR_DEVICE_NOT_CONNECTED：设备不在缓存/范围内
)

// inquiryTimeout 是经典蓝牙 inquiry 的时长，单位 1.28 秒：4 × 1.28 ≈ 5.1 秒。
const inquiryTimeout = 4

// errNoService 表示设备没有可开关的已安装服务，无法经服务路径连接。
var errNoService = errors.New("该设备不支持应用内连接，可在系统设置中管理")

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

// winGUID 是 Windows GUID 的内存布局（16 字节），用于服务开关。
type winGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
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
	handle, release, err := openRadio()
	if err != nil {
		return nil, err
	}
	defer release()
	return listDevices(handle, bluetoothDeviceSearchParams{
		ReturnAuthenticated: 1,
		ReturnRemembered:    1,
		ReturnConnected:     1,
		ReturnUnknown:       0,
		IssueInquiry:        0,
		TimeoutMultiplier:   1,
	})
}

// Scan 发起一次经典蓝牙 inquiry，返回附近可发现的设备（阻塞约 5 秒）。
// 只覆盖经典/双模可发现设备，不含纯 BLE 设备。调用方应在 goroutine 中运行。
func Scan() ([]Device, error) {
	handle, release, err := openRadio()
	if err != nil {
		return nil, err
	}
	defer release()
	return listDevices(handle, bluetoothDeviceSearchParams{
		ReturnAuthenticated: 1,
		ReturnRemembered:    1,
		ReturnUnknown:       1,
		ReturnConnected:     1,
		IssueInquiry:        1,
		TimeoutMultiplier:   inquiryTimeout,
	})
}

// Pair配对指定地址的设备。会弹出系统配对对话框并阻塞至用户完成或取消。
// 调用方应在 goroutine 中运行。
func Pair(addr uint64) error {
	handle, release, err := openRadio()
	if err != nil {
		return err
	}
	defer release()

	info := bluetoothDeviceInfo{
		Size:    uint32(unsafe.Sizeof(bluetoothDeviceInfo{})),
		Address: addr,
	}
	// MITMProtectionNotRequired：SSP 设备按能力自动协商，与系统设置页行为一致。
	r0, _, _ := procBluetoothAuthenticateDeviceEx.Call(
		0, // hwndParent：由系统决定配对对话框的归属
		handle,
		uintptr(unsafe.Pointer(&info)),
		0, // 无 OOB 数据
		0, // MITMProtectionNotRequired
	)
	switch code := uint32(r0); code {
	case errorSuccess:
		return nil
	case errorNoMoreItems:
		return errors.New("已取消配对")
	case errorDeviceNotConnected:
		return errors.New("设备不在范围内")
	default:
		return fmt.Errorf("配对失败: 系统错误 %d", code)
	}
}

// Unpair 取消配对指定设备，并释放本应用持有的音频连接缓存。
// 调用方应在 goroutine 中运行。
func Unpair(addr uint64) error {
	// 设备即将移除，先关掉我们打开的音频连接，避免残留 COM 引用。
	_, _ = disconnectAudio(addr)
	clearDisabled(addr)

	target := addr
	r0, _, _ := procBluetoothRemoveDevice.Call(uintptr(unsafe.Pointer(&target)))
	if code := uint32(r0); code != errorSuccess {
		return fmt.Errorf("取消配对失败: 系统错误 %d", code)
	}
	return nil
}

// Connect 连接指定设备：音频设备优先走 AudioPlaybackConnection，失败或
// 非音频设备回退到「枚举已安装服务并逐个启用」的通用路径。
// 调用方应在 goroutine 中运行。
func Connect(addr uint64) error {
	attempted, audioErr := connectAudio(addr)
	if attempted && audioErr == nil {
		return waitConnected(addr, true, 8*time.Second)
	}
	svcErr := setServices(addr, true)
	if svcErr == nil {
		return waitConnected(addr, true, 8*time.Second)
	}
	// 两条路都失败：有具体音频错误时优先报告它，否则报告服务路径的错误。
	if errors.Is(svcErr, errNoService) && audioErr != nil {
		return audioErr
	}
	return svcErr
}

// Disconnect 断开指定设备：先关闭本应用打开的音频连接，再禁用其已安装服务。
// 调用方应在 goroutine 中运行。
func Disconnect(addr uint64) error {
	_, audioErr := disconnectAudio(addr)
	svcErr := setServices(addr, false)
	if waitConnected(addr, false, 5*time.Second) == nil {
		return nil
	}
	// 未能断开：报告最具体的错误，超时则给出引导提示。
	if svcErr != nil && !errors.Is(svcErr, errNoService) {
		return svcErr
	}
	if audioErr != nil {
		return audioErr
	}
	return errors.New("断开超时，可在系统设置中管理")
}

// setServices 启用（enable=true）或禁用（enable=false）设备的已安装服务。
// 禁用成功的 GUID 记入进程内缓存，供下次连接重新启用（已禁用的服务不再被
// BluetoothEnumerateInstalledServices 枚举）。单个服务失败不中断整体流程。
func setServices(addr uint64, enable bool) error {
	handle, release, err := openRadio()
	if err != nil {
		return err
	}
	defer release()

	info := bluetoothDeviceInfo{
		Size:    uint32(unsafe.Sizeof(bluetoothDeviceInfo{})),
		Address: addr,
	}
	// 服务开关需要完整的设备信息，先从系统缓存回填。
	if r0, _, _ := procBluetoothGetDeviceInfo.Call(handle, uintptr(unsafe.Pointer(&info))); uint32(r0) != errorSuccess {
		return fmt.Errorf("读取设备信息失败: 系统错误 %d", uint32(r0))
	}

	guids, err := installedServices(handle, &info)
	if err != nil {
		return err
	}
	if enable {
		// 启用路径取「当前仍启用的」与「本会话曾被我们禁用的」之并集。
		for _, g := range cachedDisabled(addr) {
			if !slices.Contains(guids, g) {
				guids = append(guids, g)
			}
		}
	}
	if len(guids) == 0 {
		return errNoService
	}

	flags := uintptr(0)
	if enable {
		flags = 1
	}
	var (
		lastErr error
		done    []winGUID
	)
	for i := range guids {
		r0, _, _ := procBluetoothSetServiceState.Call(
			handle,
			uintptr(unsafe.Pointer(&info)),
			uintptr(unsafe.Pointer(&guids[i])),
			flags,
		)
		if uint32(r0) == errorSuccess {
			done = append(done, guids[i])
		} else {
			lastErr = fmt.Errorf("切换服务状态失败: 系统错误 %d", uint32(r0))
		}
	}
	if enable {
		if len(done) > 0 {
			clearDisabled(addr)
			return nil
		}
		return lastErr
	}
	if len(done) > 0 {
		rememberDisabled(addr, done)
		return nil
	}
	return lastErr
}

// installedServices 返回设备当前已启用（已安装）的服务 GUID。
func installedServices(handle uintptr, info *bluetoothDeviceInfo) ([]winGUID, error) {
	var count uint32
	r0, _, _ := procBluetoothEnumerateInstalledServices.Call(
		handle,
		uintptr(unsafe.Pointer(info)),
		uintptr(unsafe.Pointer(&count)),
		0,
	)
	if code := uint32(r0); code != errorSuccess && code != errorMoreData {
		return nil, fmt.Errorf("读取设备服务失败: 系统错误 %d", code)
	}
	if count == 0 {
		return nil, nil
	}
	guids := make([]winGUID, count)
	r0, _, _ = procBluetoothEnumerateInstalledServices.Call(
		handle,
		uintptr(unsafe.Pointer(info)),
		uintptr(unsafe.Pointer(&count)),
		uintptr(unsafe.Pointer(&guids[0])),
	)
	if code := uint32(r0); code != errorSuccess && code != errorMoreData {
		return nil, fmt.Errorf("读取设备服务失败: 系统错误 %d", code)
	}
	// 两次调用间服务数量可能变化：缓冲不足时 count 会大于实际写入量，夹紧避免越界。
	return guids[:min(int(count), len(guids))], nil
}

// waitConnected 轮询已配对列表，直到设备的 Connected 标志符合 want。
// want=false 时设备从列表中消失也视为已断开。
func waitConnected(addr uint64, want bool, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		devices, err := Devices()
		if err == nil {
			found := false
			for _, d := range devices {
				if d.Address != addr {
					continue
				}
				found = true
				if d.Connected == want {
					return nil
				}
			}
			if !found && !want {
				return nil
			}
		}
		if time.Now().After(deadline) {
			if want {
				return errors.New("连接超时，请确认设备已开机并在范围内")
			}
			return errors.New("断开超时，可在系统设置中管理")
		}
		time.Sleep(400 * time.Millisecond)
	}
}

// openRadio 打开默认蓝牙无线电句柄，返回句柄与释放函数。
func openRadio() (radioHandle uintptr, release func(), err error) {
	params := bluetoothFindRadioParams{Size: uint32(unsafe.Sizeof(bluetoothFindRadioParams{}))}
	var findHandle, handle uintptr
	r0, _, _ := procBluetoothFindFirstRadio.Call(
		uintptr(unsafe.Pointer(&params)),
		uintptr(unsafe.Pointer(&handle)),
	)
	if r0 == 0 || handle == 0 {
		if handle != 0 {
			windows.CloseHandle(windows.Handle(handle))
		}
		return 0, nil, errors.New("未检测到蓝牙适配器")
	}
	findHandle = r0
	return handle, func() {
		windows.CloseHandle(windows.Handle(handle))
		procBluetoothFindRadioClose.Call(findHandle)
	}, nil
}

// listDevices 按 search 枚举设备。search.Size 与 search.Radio 由本函数填充。
func listDevices(radioHandle uintptr, search bluetoothDeviceSearchParams) ([]Device, error) {
	search.Size = uint32(unsafe.Sizeof(search))
	search.Radio = radioHandle

	var info bluetoothDeviceInfo
	info.Size = uint32(unsafe.Sizeof(info))
	handle, _, _ := procBluetoothFindFirstDevice.Call(
		uintptr(unsafe.Pointer(&search)),
		uintptr(unsafe.Pointer(&info)),
	)
	if handle == 0 {
		return nil, nil // 没有匹配的设备（含 inquiry 无结果）
	}
	defer procBluetoothFindDeviceClose.Call(handle)

	var devices []Device
	for {
		devices = append(devices, deviceFromInfo(info))
		info.Size = uint32(unsafe.Sizeof(info))
		ok, _, _ := procBluetoothFindNextDevice.Call(handle, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			break
		}
	}
	slices.SortFunc(devices, compareDevices)
	return devices, nil
}

func deviceFromInfo(info bluetoothDeviceInfo) Device {
	name := utf16String(info.Name[:])
	if name == "" {
		// 未广播名称的设备用地址做显示名，保证扫描列表可辨识。
		name = formatAddress(info.Address)
	}
	return Device{
		Name:       name,
		Address:    info.Address,
		Connected:  info.Connected != 0,
		Remembered: info.Remembered != 0,
		Paired:     info.Authenticated != 0,
	}
}

// compareDevices 已连接在前，其余按名称排序。
func compareDevices(a, b Device) int {
	switch {
	case a.Connected != b.Connected:
		if a.Connected {
			return -1
		}
		return 1
	default:
		return strings.Compare(a.Name, b.Name)
	}
}

// formatAddress 把 48 位蓝牙地址格式化为 XX:XX:XX:XX:XX:XX。
func formatAddress(addr uint64) string {
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
		byte(addr>>40), byte(addr>>32), byte(addr>>24),
		byte(addr>>16), byte(addr>>8), byte(addr))
}

// 进程内记住被我们禁用过的服务 GUID：BluetoothSetServiceState(0) 之后这些
// 服务不再出现在 BluetoothEnumerateInstalledServices 的结果里，连接时需要
// 它们才能重新启用。仅存活于本进程，跨进程重启后的降级见 Connect 的错误提示。
var (
	disabledMu       sync.Mutex
	disabledServices = map[uint64][]winGUID{}
)

func cachedDisabled(addr uint64) []winGUID {
	disabledMu.Lock()
	defer disabledMu.Unlock()
	return slices.Clone(disabledServices[addr])
}

func rememberDisabled(addr uint64, guids []winGUID) {
	disabledMu.Lock()
	defer disabledMu.Unlock()
	cur := disabledServices[addr]
	for _, g := range guids {
		if !slices.Contains(cur, g) {
			cur = append(cur, g)
		}
	}
	disabledServices[addr] = cur
}

func clearDisabled(addr uint64) {
	disabledMu.Lock()
	defer disabledMu.Unlock()
	delete(disabledServices, addr)
}

func utf16String(buf []uint16) string {
	for i, v := range buf {
		if v == 0 {
			return windows.UTF16ToString(buf[:i])
		}
	}
	return windows.UTF16ToString(buf)
}
