//go:build windows && amd64

package bluetooth

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/deploymenttheory/go-bindings-winrt/bindings/runtime/winrt"
	winbt "github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/devices/bluetooth"
	"github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/foundation"
	"github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/media/audio"
)

// audioConns 缓存本进程打开的音频连接：连接对象存活期间保持音频路由，
// 断开/取消配对时 Close 并 Release。仅在音频路径连接成功后写入。
var (
	audioMu    sync.Mutex
	audioConns = map[uint64]*audio.IAudioPlaybackConnection{}
)

// connectAudio 尝试用 AudioPlaybackConnection 连接指定地址的音频设备。
// attempted=false 表示设备不支持音频连接或 WinRT 不可用，调用方应回退服务路径；
// attempted=true 且 err!=nil 表示确认是音频设备但打开/启动失败。
// 调用方应在 goroutine 中运行；本函数锁定 OS 线程并初始化 WinRT。
func connectAudio(addr uint64) (attempted bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := winrt.Initialize(); err != nil {
		return false, nil // WinRT 不可用 → 交由服务路径
	}

	// 缓存里的旧连接可能已随设备断开失效：先关掉再重建，避免复用失效对象。
	audioMu.Lock()
	stale := audioConns[addr]
	delete(audioConns, addr)
	audioMu.Unlock()
	if stale != nil {
		closeAudioConn(stale)
	}

	// WinRT 只认 DeviceId 不认地址：地址 → BluetoothDevice → DeviceId。
	statics, err := winbt.BluetoothDeviceStatics()
	if err != nil {
		return false, nil
	}
	defer statics.Release()

	op, err := statics.FromBluetoothAddressAsync(addr)
	if err != nil {
		return false, nil
	}
	defer op.Release()

	dev, err := op.Await()
	if err != nil || dev == nil {
		return false, nil
	}
	defer dev.Release()

	id, err := dev.DeviceId()
	if err != nil || id == "" {
		return false, nil
	}

	apc, err := audio.AudioPlaybackConnectionStatics()
	if err != nil {
		return false, nil
	}
	defer apc.Release()

	conn, err := apc.TryCreateFromId(id)
	if err != nil || conn == nil {
		return false, nil // 非音频设备 → 服务路径
	}

	// 到这里已确认是音频设备，之后的失败要向上传递。
	result, err := conn.Open()
	if err != nil {
		conn.Release()
		return true, fmt.Errorf("打开音频连接失败: %w", err)
	}
	status, sErr := result.Status()
	result.Release()
	if sErr != nil {
		conn.Release()
		return true, fmt.Errorf("读取音频连接状态失败: %w", sErr)
	}
	if status != audio.AudioPlaybackConnectionOpenResultStatusSuccess {
		conn.Release()
		return true, fmt.Errorf("打开音频连接失败（状态 %d）", int(status))
	}
	if err := conn.Start(); err != nil {
		conn.Release()
		return true, fmt.Errorf("启动音频连接失败: %w", err)
	}

	audioMu.Lock()
	audioConns[addr] = conn
	audioMu.Unlock()
	return true, nil
}

// disconnectAudio 关闭本进程为 addr 打开的音频连接。
// closed=false 表示没有可关的连接（非音频设备或从未连接成功）。
// 调用方应在 goroutine 中运行。
func disconnectAudio(addr uint64) (closed bool, err error) {
	audioMu.Lock()
	conn := audioConns[addr]
	delete(audioConns, addr)
	audioMu.Unlock()
	if conn == nil {
		return false, nil
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := winrt.Initialize(); err != nil {
		conn.Release()
		return true, err
	}
	closeAudioConn(conn)
	return true, nil
}

// closeAudioConn 关闭（IClosable）并释放一个音频连接对象。
// 调用方须已初始化 WinRT。
func closeAudioConn(conn *audio.IAudioPlaybackConnection) {
	if closable, err := winrt.QueryInterface[foundation.IClosable](
		unsafe.Pointer(conn), &foundation.IID_IClosable,
	); err == nil {
		_ = closable.Close()
		closable.Release()
	}
	conn.Release()
}
