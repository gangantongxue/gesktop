//go:build windows

package sysinfo

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	pdhDLL   = windows.NewLazySystemDLL("pdh.dll")

	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procPdhOpenQueryW        = pdhDLL.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounter = pdhDLL.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData  = pdhDLL.NewProc("PdhCollectQueryData")
	procPdhGetCounterArray   = pdhDLL.NewProc("PdhGetFormattedCounterArrayW")
	procPdhCloseQuery        = pdhDLL.NewProc("PdhCloseQuery")
)

const (
	pdhFmtDouble = 0x00000200
	pdhMoreData  = 0x800007D2
	pdhStatusOK  = uint32(0)
)

type fileTime struct {
	Low  uint32
	High uint32
}

func (f fileTime) Value() uint64 {
	return uint64(f.Low) | uint64(f.High)<<32
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

type pdhCounterValue struct {
	Status      uint32
	_           uint32
	DoubleValue float64
}

type pdhCounterItem struct {
	Name  *uint16
	Value pdhCounterValue
}

type windowsMetricsProvider struct {
	cpuMu         sync.Mutex
	cpuPrevIdle   uint64
	cpuPrevKernel uint64
	cpuPrevUser   uint64
	cpuHavePrev   bool

	gpuMu      sync.Mutex
	gpuQuery   uintptr
	gpuCounter uintptr
	gpuReady   bool
	gpuTried   bool
}

func newMetricsProvider() metricsProvider { return &windowsMetricsProvider{} }

func (p *windowsMetricsProvider) Sample() metrics {
	return metrics{
		CPU:    p.sampleCPU(),
		Memory: sampleMemory(),
		GPU:    p.sampleGPU(),
		HasGPU: p.hasGPU(),
	}
}

func (p *windowsMetricsProvider) sampleCPU() int {
	var idle, kernel, user fileTime
	r0, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r0 == 0 {
		return 0
	}
	curIdle, curKernel, curUser := idle.Value(), kernel.Value(), user.Value()

	p.cpuMu.Lock()
	defer p.cpuMu.Unlock()
	if !p.cpuHavePrev {
		p.cpuPrevIdle, p.cpuPrevKernel, p.cpuPrevUser = curIdle, curKernel, curUser
		p.cpuHavePrev = true
		return 0
	}
	idleDelta := curIdle - p.cpuPrevIdle
	kernelDelta := curKernel - p.cpuPrevKernel
	userDelta := curUser - p.cpuPrevUser
	p.cpuPrevIdle, p.cpuPrevKernel, p.cpuPrevUser = curIdle, curKernel, curUser
	totalDelta := kernelDelta + userDelta
	if totalDelta == 0 {
		return 0
	}
	pct := int((1 - float64(idleDelta)/float64(totalDelta)) * 100)
	return min(max(pct, 0), 100)
}

func sampleMemory() int {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r0, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r0 == 0 {
		return 0
	}
	return int(m.MemoryLoad)
}

// hasGPU 判断 PDH 计数器是否可用；结果缓存，失败后不再反复尝试。
func (p *windowsMetricsProvider) hasGPU() bool {
	p.gpuMu.Lock()
	defer p.gpuMu.Unlock()
	if !p.gpuTried {
		p.initPDHLocked()
	}
	return p.gpuReady
}

func (p *windowsMetricsProvider) initPDHLocked() {
	p.gpuTried = true
	r0, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&p.gpuQuery)))
	if r0 != 0 || p.gpuQuery == 0 {
		return
	}
	name, err := windows.UTF16PtrFromString(`\GPU Engine(*)\Utilization Percentage`)
	if err != nil {
		return
	}
	r0, _, _ = procPdhAddEnglishCounter.Call(
		p.gpuQuery, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&p.gpuCounter)))
	if r0 != 0 {
		procPdhCloseQuery.Call(p.gpuQuery)
		p.gpuQuery = 0
		return
	}
	p.gpuReady = true
}

func (p *windowsMetricsProvider) sampleGPU() int {
	p.gpuMu.Lock()
	defer p.gpuMu.Unlock()
	if !p.gpuTried {
		p.initPDHLocked()
	}
	if !p.gpuReady {
		return 0
	}
	if r0, _, _ := procPdhCollectQueryData.Call(p.gpuQuery); r0 != 0 {
		return 0
	}

	var bufSize, itemCount uint32
	// 第一次调用只取缓冲区大小：ItemBuffer 传 NULL。
	r0, _, _ := procPdhGetCounterArray.Call(
		p.gpuCounter,
		pdhFmtDouble,
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		0,
	)
	if r0 != pdhMoreData && r0 != 0 {
		return 0
	}
	if bufSize == 0 || itemCount == 0 {
		return 0
	}
	buf := make([]byte, bufSize)
	r0, _, _ = procPdhGetCounterArray.Call(
		p.gpuCounter,
		pdhFmtDouble,
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if r0 != 0 {
		return 0
	}
	items := unsafe.Slice((*pdhCounterItem)(unsafe.Pointer(&buf[0])), int(itemCount))
	var sum float64
	for _, item := range items {
		if item.Value.Status == pdhStatusOK && item.Value.DoubleValue > 0 {
			sum += item.Value.DoubleValue
		}
	}
	return int(min(sum, 100) + 0.5)
}

func (p *windowsMetricsProvider) Close() {
	p.gpuMu.Lock()
	defer p.gpuMu.Unlock()
	if p.gpuReady && p.gpuQuery != 0 {
		procPdhCloseQuery.Call(p.gpuQuery)
		p.gpuQuery, p.gpuCounter, p.gpuReady = 0, 0, false
	}
}
