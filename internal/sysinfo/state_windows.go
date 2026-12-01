//go:build windows

package sysinfo

import (
	"log/slog"
	"sync"
	"unsafe"

	"gesktop/internal/netinfo"

	"golang.org/x/sys/windows"
)

// GUID_ACDC_POWER_SOURCE / GUID_BATTERY_PERCENTAGE_REMAINING。
var (
	guidACDCPowerSource = windows.GUID{
		Data1: 0x5D3E9A59, Data2: 0xE9D5, Data3: 0x4B00,
		Data4: [8]byte{0xA6, 0xBD, 0xFF, 0x34, 0xFF, 0x51, 0x65, 0x48},
	}
	guidBatteryPercentage = windows.GUID{
		Data1: 0xA7AD8041, Data2: 0xB45A, Data3: 0x4CAE,
		Data4: [8]byte{0x87, 0xA3, 0xEE, 0xCB, 0xB4, 0x68, 0xA9, 0xE1},
	}
)

var (
	kernel32State       = windows.NewLazySystemDLL("kernel32.dll")
	powrprofState       = windows.NewLazySystemDLL("powrprof.dll")
	procGetSystemPower  = kernel32State.NewProc("GetSystemPowerStatus")
	procPowerRegister   = powrprofState.NewProc("PowerSettingRegisterNotification")
	procPowerUnregister = powrprofState.NewProc("PowerSettingUnregisterNotification")
)

const deviceNotifyCallback = 0x00000002

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type deviceNotifySubscribeParameters struct {
	Callback uintptr
	Context  uintptr
}

type powerWatcher struct {
	onEvent func()
	handles [2]uintptr
}

func newPowerWatcher(onEvent func()) *powerWatcher {
	return &powerWatcher{onEvent: onEvent}
}

func (p *powerWatcher) ensure() {
	if p.handles[0] != 0 || p.handles[1] != 0 {
		return
	}
	callback := windows.NewCallback(func(context unsafe.Pointer, _ uintptr, _ unsafe.Pointer) uintptr {
		if w := (*powerWatcher)(context); w != nil && w.onEvent != nil {
			w.onEvent()
		}
		return 0
	})
	params := deviceNotifySubscribeParameters{
		Callback: callback,
		Context:  uintptr(unsafe.Pointer(p)),
	}
	guids := []*windows.GUID{&guidACDCPowerSource, &guidBatteryPercentage}
	for i, guid := range guids {
		var handle uintptr
		r0, _, _ := procPowerRegister.Call(
			uintptr(unsafe.Pointer(guid)),
			deviceNotifyCallback,
			uintptr(unsafe.Pointer(&params)),
			uintptr(unsafe.Pointer(&handle)),
		)
		if r0 != 0 || handle == 0 {
			slog.Warn("register power setting notification failed", "guid", i, "err", r0)
			continue
		}
		p.handles[i] = handle
	}
}

func (p *powerWatcher) close() {
	for i, handle := range p.handles {
		if handle != 0 {
			procPowerUnregister.Call(handle)
			p.handles[i] = 0
		}
	}
}

func readPowerStatus() (systemPowerStatus, bool) {
	var s systemPowerStatus
	r0, _, _ := procGetSystemPower.Call(uintptr(unsafe.Pointer(&s)))
	return s, r0 != 0
}

func readPowerState() state {
	s, ok := readPowerStatus()
	if !ok || s.BatteryFlag == 128 {
		return state{HasBattery: false}
	}
	pct := int(s.BatteryLifePercent)
	if pct > 100 {
		pct = 0
	}
	return state{
		Battery:         pct,
		BatteryCharging: s.ACLineStatus == 1,
		HasBattery:      true,
	}
}

type windowsStateProvider struct {
	update func(state)

	audio         *audioWatcher
	power         *powerWatcher
	networkCancel func()

	mu      sync.Mutex
	current state
}

func newStateProvider() stateProvider { return &windowsStateProvider{} }

func (p *windowsStateProvider) Start(update func(state)) {
	p.update = update
	p.audio = newAudioWatcher(func(volume int, muted bool) {
		p.set(func(s *state) {
			s.Volume = volume
			s.Muted = muted
		})
	})
	p.power = newPowerWatcher(func() { p.refreshBattery() })
	p.power.ensure()
	p.networkCancel = netinfo.Watch(func() { p.refreshNetwork() })
}

// Refresh 在采样 goroutine 上做一次完整兜底查询。
func (p *windowsStateProvider) Refresh() {
	volume, muted := p.audio.sample()
	battery := readPowerState()
	network := netinfo.Current()
	p.set(func(s *state) {
		s.Volume = volume
		s.Muted = muted
		s.Battery = battery.Battery
		s.BatteryCharging = battery.BatteryCharging
		s.HasBattery = battery.HasBattery
		s.NetworkKind = NetworkKind(network.Kind)
		s.NetworkUp = network.Up()
		s.WiFiSSID = network.WiFiSSID
		s.WiFiSignal = network.WiFiSignal
		s.WiFiEnabled = network.WiFiEnabled
	})
}

func (p *windowsStateProvider) refreshBattery() {
	battery := readPowerState()
	p.set(func(s *state) {
		s.Battery = battery.Battery
		s.BatteryCharging = battery.BatteryCharging
		s.HasBattery = battery.HasBattery
	})
}

func (p *windowsStateProvider) refreshNetwork() {
	network := netinfo.Current()
	p.set(func(s *state) {
		s.NetworkKind = NetworkKind(network.Kind)
		s.NetworkUp = network.Up()
		s.WiFiSSID = network.WiFiSSID
		s.WiFiSignal = network.WiFiSignal
		s.WiFiEnabled = network.WiFiEnabled
	})
}

func (p *windowsStateProvider) set(update func(*state)) {
	p.mu.Lock()
	update(&p.current)
	next := p.current
	p.mu.Unlock()
	if p.update != nil {
		p.update(next)
	}
}

func (p *windowsStateProvider) Close() {
	if p.networkCancel != nil {
		p.networkCancel()
		p.networkCancel = nil
	}
	if p.power != nil {
		p.power.close()
	}
	if p.audio != nil {
		p.audio.close()
	}
}
