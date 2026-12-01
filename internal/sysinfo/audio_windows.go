//go:build windows

package sysinfo

import (
	"log/slog"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var ole32Audio = windows.NewLazySystemDLL("ole32.dll")
var procCoCreateInstanceAudio = ole32Audio.NewProc("CoCreateInstance")

var (
	clsidMMDeviceEnumerator = windows.GUID{
		Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C,
		Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E},
	}
	iidMMDeviceEnumerator = windows.GUID{
		Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35,
		Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6},
	}
	iidAudioEndpointVolume = windows.GUID{
		Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546,
		Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A},
	}
)

func comCall(iface unsafe.Pointer, index uintptr, args ...uintptr) uintptr {
	vt := *(*unsafe.Pointer)(iface)
	fn := *(*uintptr)(unsafe.Add(vt, index*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(iface))
	all = append(all, args...)
	ret, _, _ := syscall.SyscallN(fn, all...)
	return ret
}

// createEndpointVolume 在当前线程创建 IAudioEndpointVolume，调用方负责释放返回的接口。
func createEndpointVolume() (enumerator, volume unsafe.Pointer) {
	var e unsafe.Pointer
	r0, _, _ := procCoCreateInstanceAudio.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		uintptr(windows.CLSCTX_INPROC_SERVER),
		uintptr(unsafe.Pointer(&iidMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&e)),
	)
	if r0 != 0 || e == nil {
		slog.Warn("create audio device enumerator failed", "hr", r0)
		return nil, nil
	}
	// eRender=0, eMultimedia=1
	var device unsafe.Pointer
	hr := comCall(e, 4, 0, 1, uintptr(unsafe.Pointer(&device)))
	if hr != 0 || device == nil {
		slog.Warn("get default audio endpoint failed", "hr", hr)
		comCall(e, 2)
		return nil, nil
	}
	vol := activateEndpointVolume(device)
	comCall(device, 2)
	if vol != nil {
		return e, vol
	}

	// 某些默认端点（例如 HDMI/virtual）不实现 IAudioEndpointVolume，
	// 退回到第一个支持音量控制的活动播放端点。
	vol = findVolumeEndpoint(e)
	if vol != nil {
		return e, vol
	}
	slog.Warn("no audio endpoint with volume control")
	comCall(e, 2)
	return nil, nil
}

// activateEndpointVolume 在设备上激活 IAudioEndpointVolume。
func activateEndpointVolume(device unsafe.Pointer) unsafe.Pointer {
	var vol unsafe.Pointer
	iid := iidAudioEndpointVolume
	// IMMDevice: IUnknown(0-2), Activate(3), OpenPropertyStore(4), GetId(5), GetState(6)。
	hr := comCall(device, 3,
		uintptr(unsafe.Pointer(&iid)),
		0x17, // CLSCTX_ALL
		0,
		uintptr(unsafe.Pointer(&vol)),
	)
	runtime.KeepAlive(iid)
	if hr != 0 || vol == nil {
		return nil
	}
	return vol
}

// findVolumeEndpoint 枚举活动播放端点，返回第一个支持 IAudioEndpointVolume 的接口。
func findVolumeEndpoint(enumerator unsafe.Pointer) unsafe.Pointer {
	var collection unsafe.Pointer
	// EnumAudioEndpoints(eRender=0, DEVICE_STATE_ACTIVE=1)。
	hr := comCall(enumerator, 3, 0, 1, uintptr(unsafe.Pointer(&collection)))
	if hr != 0 || collection == nil {
		return nil
	}
	defer comCall(collection, 2)

	var count uint32
	if hr := comCall(collection, 3, uintptr(unsafe.Pointer(&count))); hr != 0 {
		return nil
	}
	for i := range count {
		var device unsafe.Pointer
		if hr := comCall(collection, 4, uintptr(i), uintptr(unsafe.Pointer(&device))); hr != 0 || device == nil {
			continue
		}
		vol := activateEndpointVolume(device)
		comCall(device, 2)
		if vol != nil {
			return vol
		}
	}
	return nil
}

const (
	audioRegisterControlChangeNotify   = 3
	audioUnregisterControlChangeNotify = 4
	audioSetMasterVolumeLevelScalar    = 7
	audioGetMasterVolumeLevelScalar    = 9
	audioSetMute                       = 14
	audioGetMute                       = 15
)

type audioVolumeNotificationData struct {
	EventContext windows.GUID
	Muted        int32
	MasterVolume float32
	ChannelCount uint32
}

type audioSink struct {
	vtbl unsafe.Pointer
}

var (
	audioSinkOnce   sync.Once
	audioSinkVTable [4]uintptr
	audioSinkTarget atomic.Pointer[audioWatcher]
)

func initAudioSink() {
	audioSinkOnce.Do(func() {
		audioSinkVTable[0] = windows.NewCallback(func(_, _, _ uintptr) uintptr {
			return 0x80004002 // E_NOINTERFACE
		})
		audioSinkVTable[1] = windows.NewCallback(func(uintptr) uintptr { return 1 })
		audioSinkVTable[2] = windows.NewCallback(func(uintptr) uintptr { return 1 })
		audioSinkVTable[3] = windows.NewCallback(func(_, data unsafe.Pointer) uintptr {
			if w := audioSinkTarget.Load(); w != nil && data != nil {
				w.onNotify((*audioVolumeNotificationData)(data))
			}
			return 0
		})
	})
}

// audioWatcher 在采样 goroutine 上创建音频端点并注册音量/静音变化回调。
type audioWatcher struct {
	onEvent func(volume int, muted bool)

	mu             sync.Mutex
	enumerator     unsafe.Pointer
	volume         unsafe.Pointer
	sink           *audioSink
	registered     bool
	initialized    bool
	comInitialized bool

	lastVolume int
	lastMuted  bool
}

func newAudioWatcher(onEvent func(volume int, muted bool)) *audioWatcher {
	return &audioWatcher{onEvent: onEvent}
}

func (a *audioWatcher) ensure() {
	if a.initialized {
		return
	}
	a.initialized = true

	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err == nil {
		a.comInitialized = true
	} else {
		// RPC_E_CHANGED_MODE 表示线程已在别的 apartment；对象仍可创建。
		slog.Debug("audio COM initialize", "err", err)
	}

	e, vol := createEndpointVolume()
	if vol == nil {
		slog.Warn("audio endpoint unavailable")
		return
	}
	a.enumerator, a.volume = e, vol

	initAudioSink()
	a.sink = &audioSink{vtbl: unsafe.Pointer(&audioSinkVTable[0])}
	audioSinkTarget.Store(a)
	if hr := comCall(vol, audioRegisterControlChangeNotify, uintptr(unsafe.Pointer(a.sink))); hr != 0 {
		slog.Warn("register audio volume notification failed", "hr", hr)
		return
	}
	a.registered = true
}

func (a *audioWatcher) sample() (int, bool) {
	a.ensure()
	a.mu.Lock()
	lastVolume, lastMuted := a.lastVolume, a.lastMuted
	volumePtr := a.volume
	a.mu.Unlock()
	if volumePtr == nil {
		return lastVolume, lastMuted
	}
	var level float32
	if hr := comCall(volumePtr, audioGetMasterVolumeLevelScalar, uintptr(unsafe.Pointer(&level))); hr != 0 {
		return lastVolume, lastMuted
	}
	var mute int32
	if hr := comCall(volumePtr, audioGetMute, uintptr(unsafe.Pointer(&mute))); hr != 0 {
		return lastVolume, lastMuted
	}
	volume := min(max(int(level*100+0.5), 0), 100)
	muted := mute != 0
	a.mu.Lock()
	a.lastVolume, a.lastMuted = volume, muted
	a.mu.Unlock()
	return volume, muted
}

func (a *audioWatcher) onNotify(data *audioVolumeNotificationData) {
	volume := min(max(int(data.MasterVolume*100+0.5), 0), 100)
	muted := data.Muted != 0
	a.mu.Lock()
	if volume == a.lastVolume && muted == a.lastMuted {
		a.mu.Unlock()
		return
	}
	a.lastVolume, a.lastMuted = volume, muted
	callback := a.onEvent
	a.mu.Unlock()
	if callback != nil {
		callback(volume, muted)
	}
}

func (a *audioWatcher) close() {
	audioSinkTarget.CompareAndSwap(a, nil)
	if a.registered && a.volume != nil && a.sink != nil {
		comCall(a.volume, audioUnregisterControlChangeNotify, uintptr(unsafe.Pointer(a.sink)))
		a.registered = false
	}
	if a.volume != nil {
		comCall(a.volume, 2)
		a.volume = nil
	}
	if a.enumerator != nil {
		comCall(a.enumerator, 2)
		a.enumerator = nil
	}
	a.sink = nil
	if a.comInitialized {
		windows.CoUninitialize()
		a.comInitialized = false
	}
}

// initCOMForCall 保证 UI 线程调用音频接口前 COM 已初始化；返回是否由本次调用初始化。
func initCOMForCall() func() {
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err == nil {
		return windows.CoUninitialize
	}
	return func() {}
}

// SetVolume 设置系统默认输出设备的音量（0-100），供 UI 线程调用。
func SetVolume(value int) {
	defer initCOMForCall()()
	value = min(max(value, 0), 100)
	e, vol := createEndpointVolume()
	if vol == nil {
		return
	}
	defer comCall(e, 2)
	defer comCall(vol, 2)
	if hr := setEndpointVolumeScalar(vol, value); hr != 0 {
		slog.Warn("set audio volume failed", "hr", hr)
	}
}

// SetMuted 设置系统默认输出设备的静音状态，供 UI 线程调用。
func SetMuted(muted bool) {
	defer initCOMForCall()()
	e, vol := createEndpointVolume()
	if vol == nil {
		return
	}
	defer comCall(e, 2)
	defer comCall(vol, 2)
	var v uintptr
	if muted {
		v = 1
	}
	// BOOL 是 4 字节整数，必须传值而不是指针。
	if hr := comCall(vol, audioSetMute, v, 0); hr != 0 {
		slog.Warn("set audio mute failed", "hr", hr)
	}
}
