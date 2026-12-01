// Package sysinfo 为顶栏提供统一的系统指标快照与后台采样器。
package sysinfo

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// NetworkKind 是当前默认路由使用的网络类型。
type NetworkKind uint8

const (
	NetworkNone NetworkKind = iota
	NetworkEthernet
	NetworkWiFi
)

// Snapshot 是一次采样的结果，UI 只读这个值。
type Snapshot struct {
	CPU             int
	Memory          int
	GPU             int
	HasGPU          bool
	Battery         int
	BatteryCharging bool
	HasBattery      bool
	Volume          int
	Muted           bool
	NetworkKind     NetworkKind
	NetworkUp       bool
	WiFiSSID        string
	WiFiSignal      int
	WiFiEnabled     bool
}

// metrics 是真正需要周期采样的性能指标。
type metrics struct {
	CPU    int
	Memory int
	GPU    int
	HasGPU bool
}

// metricsProvider 是平台相关的性能采样实现。
type metricsProvider interface {
	Sample() metrics
	Close()
}

// state 是事件驱动的系统状态。
type state struct {
	Battery         int
	BatteryCharging bool
	HasBattery      bool
	Volume          int
	Muted           bool
	NetworkKind     NetworkKind
	NetworkUp       bool
	WiFiSSID        string
	WiFiSignal      int
	WiFiEnabled     bool
}

// stateProvider 是平台相关的事件监听实现。
type stateProvider interface {
	Start(update func(state))
	Refresh()
	Close()
}

// Sampler 周期采样性能指标，并接收事件驱动的系统状态变化。
//
// 只有 CPU/内存/GPU 使用 1 秒定时器；音量、电池、网络由系统事件更新，
// 另有一个 30 秒兜底刷新，用于补偿驱动/事件丢失。
type Sampler struct {
	metrics  metricsProvider
	state    stateProvider
	interval time.Duration

	metricsValue atomic.Pointer[metrics]
	stateValue   atomic.Pointer[state]

	onChange func()

	paused    atomic.Bool
	stopCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
}

// NewSampler 创建采样器。interval 小于等于 0 时使用 1 秒。
func NewSampler(interval time.Duration, onChange func()) *Sampler {
	if interval <= 0 {
		interval = time.Second
	}
	s := &Sampler{
		metrics:  newMetricsProvider(),
		state:    newStateProvider(),
		interval: interval,
		onChange: onChange,
		stopCh:   make(chan struct{}),
	}
	emptyMetrics := metrics{}
	emptyState := state{}
	s.metricsValue.Store(&emptyMetrics)
	s.stateValue.Store(&emptyState)
	return s
}

// Start 启动采样与事件监听，只能调用一次。
func (s *Sampler) Start() {
	s.startOnce.Do(func() {
		s.state.Start(s.updateState)
		go s.loop()
	})
}

func (s *Sampler) loop() {
	// 音频 COM 对象和 PDH 查询有线程亲和性，整个循环固定在一个 OS 线程上。
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	fallback := time.NewTicker(30 * time.Second)
	defer fallback.Stop()
	defer func() {
		if s.state != nil {
			s.state.Close()
		}
		if s.metrics != nil {
			s.metrics.Close()
		}
	}()

	s.sampleMetrics()
	s.state.Refresh()

	for {
		select {
		case <-ticker.C:
			if !s.paused.Load() {
				s.sampleMetrics()
			}
		case <-fallback.C:
			s.state.Refresh()
		case <-s.stopCh:
			return
		}
	}
}

func (s *Sampler) sampleMetrics() {
	if s.metrics == nil {
		return
	}
	next := s.metrics.Sample()
	old := s.metricsValue.Load()
	if old != nil && *old == next {
		return
	}
	s.metricsValue.Store(&next)
	s.notify()
}

func (s *Sampler) updateState(next state) {
	old := s.stateValue.Load()
	if old != nil && *old == next {
		return
	}
	s.stateValue.Store(&next)
	s.notify()
}

func (s *Sampler) notify() {
	if s.paused.Load() {
		return
	}
	if s.onChange != nil {
		mygo.RunOnMain(s.onChange)
	}
}

// Snapshot 返回最近一次组合快照。
func (s *Sampler) Snapshot() Snapshot {
	snap := Snapshot{}
	if m := s.metricsValue.Load(); m != nil {
		snap.CPU = m.CPU
		snap.Memory = m.Memory
		snap.GPU = m.GPU
		snap.HasGPU = m.HasGPU
	}
	if st := s.stateValue.Load(); st != nil {
		snap.Battery = st.Battery
		snap.BatteryCharging = st.BatteryCharging
		snap.HasBattery = st.HasBattery
		snap.Volume = st.Volume
		snap.Muted = st.Muted
		snap.NetworkKind = st.NetworkKind
		snap.NetworkUp = st.NetworkUp
		snap.WiFiSSID = st.WiFiSSID
		snap.WiFiSignal = st.WiFiSignal
		snap.WiFiEnabled = st.WiFiEnabled
	}
	return snap
}

// Pause 暂停性能采样，用于顶栏因全屏隐藏时降低开销。系统事件仍会更新状态，
// 但不会触发重绘；Resume 时会补一次重绘。
func (s *Sampler) Pause() { s.paused.Store(true) }

// Resume 恢复性能采样。
func (s *Sampler) Resume() {
	s.paused.Store(false)
	s.notify()
}

// Stop 停止采样并释放平台资源。
func (s *Sampler) Stop() {
	s.stopOnce.Do(func() { close(s.stopCh) })
}
