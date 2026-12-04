//go:build windows

package desktop

import (
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo"
)

// PolicyOptions 启动全屏策略引擎所需的参数。
type PolicyOptions struct {
	Bar        *BarAppBar
	ConfigPath string
	// OnBarHidden 在顶栏因全屏应用隐藏后调用，用于 SPI fallback 把工作区恢复整屏。
	OnBarHidden func()
	// Dock 是底部 Dock；任意全屏策略下都隐藏，与顶栏是否保留无关。
	Dock *DockController
}

// PolicyEngine 监听前台窗口、评估全屏策略，并在主线程应用顶栏显示状态。
type PolicyEngine struct {
	opts PolicyOptions
	cfg  PolicyConfig

	events    chan struct{}
	triggerCh chan struct{}
	manualCh  chan struct{}
	stopCh    chan struct{}
	stopOnce  sync.Once
	stopped   atomic.Bool

	callbackFn        func(uintptr, uint32, uintptr, uint32, uint32, uint32, uint32) uintptr
	callback          uintptr
	foregroundHook    uintptr
	locationHook      uintptr
	locationSupported bool
	needFallback      bool
	firstEvent        atomic.Bool
}

type manualMode uint8

const (
	manualAuto manualMode = iota
	manualForceShow
	manualForceHide
)

// StartPolicyEngine 安装 WinEvent hook、读取配置并启动策略 goroutine。
// 所有初始化都在调用线程（主线程）执行。
func StartPolicyEngine(opts PolicyOptions) (*PolicyEngine, error) {
	cfg, err := LoadPolicyConfig(opts.ConfigPath)
	if err != nil {
		slog.Warn("load fullscreen policy; using defaults", "path", opts.ConfigPath, "err", err)
		cfg = DefaultPolicyConfig()
	}
	slog.Info("fullscreen policy config",
		"path", opts.ConfigPath,
		"games", cfg.Games,
		"media", cfg.Media,
		"unknownFullscreen", cfg.UnknownFullscreen,
		"mediaTopBar", cfg.MediaTopBar,
		"alwaysYieldOnFullscreen", cfg.AlwaysYieldOnFullscreen,
	)

	e := &PolicyEngine{
		opts:      opts,
		cfg:       cfg,
		events:    make(chan struct{}, 16),
		triggerCh: make(chan struct{}, 1),
		manualCh:  make(chan struct{}, 1),
		stopCh:    make(chan struct{}),
	}
	e.callbackFn = func(_ uintptr, event uint32, hwnd uintptr, idObject, idChild uint32, _ uint32, _ uint32) uintptr {
		e.onWinEvent(event, hwnd, idObject, idChild)
		return 0
	}
	e.callback = windows.NewCallback(e.callbackFn)

	e.foregroundHook = e.installHook(eventSystemForeground, eventSystemMinimizeEnd)
	if e.foregroundHook == 0 {
		slog.Warn("install foreground WinEvent hook failed; falling back to 2s polling")
	}
	e.locationHook = e.installHook(eventObjectLocationChange, eventObjectLocationChange)
	if e.locationHook == 0 {
		slog.Warn("install location WinEvent hook failed; falling back to 2s polling for window resizes")
	} else {
		e.locationSupported = true
	}
	e.needFallback = e.foregroundHook == 0 || !e.locationSupported

	go e.loop()
	e.Trigger()
	return e, nil
}

// Stop 停止策略引擎；在事件循环停止前注销 hook，可重复调用。
func (e *PolicyEngine) Stop() {
	if e == nil {
		return
	}
	e.stopOnce.Do(func() {
		e.stopped.Store(true)
		close(e.stopCh)
		if e.locationHook != 0 {
			procUnhookWinEvent.Call(e.locationHook)
			e.locationHook = 0
		}
		if e.foregroundHook != 0 {
			procUnhookWinEvent.Call(e.foregroundHook)
			e.foregroundHook = 0
		}
	})
}

// Trigger 请求尽快重新评估；可跨 goroutine 调用。
func (e *PolicyEngine) Trigger() {
	if e == nil || e.stopped.Load() {
		return
	}
	select {
	case e.triggerCh <- struct{}{}:
	default:
	}
}

// ToggleManual 切换 Ctrl+Alt+B 的手动覆盖状态。
// 自动 -> 强制显示或隐藏，手动 -> 恢复自动；可跨 goroutine 调用。
func (e *PolicyEngine) ToggleManual() {
	if e == nil || e.stopped.Load() {
		return
	}
	select {
	case e.manualCh <- struct{}{}:
	default:
	}
}

func (e *PolicyEngine) installHook(min, max uint32) uintptr {
	hook, _, callErr := procSetWinEventHook.Call(
		uintptr(min),
		uintptr(max),
		0,
		e.callback,
		0, 0,
		uintptr(wineventOutOfContext|wineventSkipOwnProcess),
	)
	if hook == 0 {
		slog.Warn("SetWinEventHook failed", "min", min, "max", max, "err", callErr)
	}
	return hook
}

func (e *PolicyEngine) onWinEvent(event uint32, hwnd uintptr, idObject, idChild uint32) {
	if e.stopped.Load() {
		return
	}
	switch event {
	case eventSystemForeground, eventSystemMinimizeEnd:
		// 只关心前台变化，直接触发一次评估。
	case eventObjectLocationChange:
		if idObject != objIDWindow || idChild != childIDSelf {
			return
		}
		fg, _, _ := procGetForegroundWindow.Call()
		if hwnd != fg {
			return
		}
	default:
		return
	}
	if e.firstEvent.CompareAndSwap(false, true) {
		slog.Info("fullscreen policy: first WinEvent received", "event", event)
	}
	select {
	case e.events <- struct{}{}:
	default:
		// 合并短时间内的连续事件；2s 兜底会重新评估。
	}
}

func (e *PolicyEngine) loop() {
	debounce := time.NewTimer(time.Hour)
	applyTimer := time.NewTimer(time.Hour)
	stopTimer(debounce)
	stopTimer(applyTimer)
	var debounceC <-chan time.Time
	var applyC <-chan time.Time
	var targetVisible bool

	var candidate *time.Ticker
	var candidateC <-chan time.Time
	var fallback *time.Ticker
	var fallbackC <-chan time.Time
	if e.needFallback {
		fallback = time.NewTicker(2 * time.Second)
		fallbackC = fallback.C
	}
	defer func() {
		stopTimer(debounce)
		stopTimer(applyTimer)
		if candidate != nil {
			candidate.Stop()
		}
		if fallback != nil {
			fallback.Stop()
		}
	}()

	lastPolicy := PolicyNormal
	manual := manualAuto
	visible := e.opts.Bar != nil && e.opts.Bar.Visible()
	dockVisible := dockVisibleFor(lastPolicy, manual)
	targetDock := dockVisible

	for {
		select {
		case <-e.stopCh:
			return
		case <-e.events:
			debounceC = resetTimer(debounce, 300*time.Millisecond)
		case <-e.triggerCh:
			debounceC = resetTimer(debounce, 0)
		case <-e.manualCh:
			// 保留正在等待的 debounce：热键只覆盖当前显示状态，
			// 之后仍要按真实前台窗口重新评估策略。
			stopTimer(applyTimer)
			applyC = nil
			if manual == manualAuto {
				if visible {
					manual = manualForceHide
				} else {
					manual = manualForceShow
				}
			} else {
				manual = manualAuto
			}
			want := barVisibleFor(lastPolicy, e.cfg, manual)
			dockWant := dockVisibleFor(lastPolicy, manual)
			if want != visible || dockWant != dockVisible {
				e.apply(want, dockWant, lastPolicy)
				visible, dockVisible = want, dockWant
			}
		case <-debounceC:
			debounceC = nil
			policy, info := EvaluateForeground(e.cfg)
			if policy != lastPolicy {
				slog.Info("fullscreen policy changed",
					"policy", policy.String(),
					"process", info.ProcessName,
					"quns", info.QUNS,
					"covers", info.CoversMonitor,
					"caption", info.HasCaption,
					"zoomed", info.Zoomed,
				)
				lastPolicy = policy
				// 新的策略优先级高于旧的手动覆盖。
				manual = manualAuto
			}
			if policy != PolicyNormal && fallbackC == nil {
				if candidate == nil {
					candidate = time.NewTicker(2 * time.Second)
					candidateC = candidate.C
				}
			} else if policy == PolicyNormal && candidate != nil {
				candidate.Stop()
				candidate = nil
				candidateC = nil
			}

			want := barVisibleFor(policy, e.cfg, manual)
			dockWant := dockVisibleFor(policy, manual)
			// 顶栏在媒体全屏下可能保持显示，但 Dock 仍要跟着策略收起，
			// 因此只要有一方的目标变了就要排一次 apply。
			if want != visible || dockWant != dockVisible {
				if applyC == nil || targetVisible != want || targetDock != dockWant {
					targetVisible, targetDock = want, dockWant
					delay := 150 * time.Millisecond
					if want {
						delay = 500 * time.Millisecond
					}
					applyC = resetTimer(applyTimer, delay)
				}
			} else {
				stopTimer(applyTimer)
				applyC = nil
			}
		case <-applyC:
			applyC = nil
			if targetVisible != visible || targetDock != dockVisible {
				e.apply(targetVisible, targetDock, lastPolicy)
				visible, dockVisible = targetVisible, targetDock
			}
		case <-candidateC:
			debounceC = resetTimer(debounce, 0)
		case <-fallbackC:
			debounceC = resetTimer(debounce, 0)
		}
	}
}

func (e *PolicyEngine) apply(visible, dockVisible bool, policy Policy) {
	mygo.RunOnMain(func() {
		if e.stopped.Load() {
			return
		}
		// Dock 只跟全屏策略走：任意全屏下都收起来，退出全屏恢复；
		// 顶栏仍按 MediaTopBar 决定是否保留。
		if e.opts.Dock != nil {
			e.opts.Dock.SetHidden(!dockVisible)
		}
		if e.opts.Bar == nil {
			return
		}
		if visible {
			if err := e.opts.Bar.Show(); err != nil {
				slog.Warn("show top bar", "err", err)
			}
			slog.Info("top bar shown", "policy", policy.String())
			return
		}
		e.opts.Bar.Hide()
		if e.opts.OnBarHidden != nil {
			e.opts.OnBarHidden()
		}
		slog.Info("top bar hidden", "policy", policy.String())
	})
}

func barVisibleFor(policy Policy, cfg PolicyConfig, manual manualMode) bool {
	switch manual {
	case manualForceShow:
		return true
	case manualForceHide:
		return false
	}
	switch policy {
	case PolicyGameFullscreen:
		return false
	case PolicyMediaFullscreen:
		return !cfg.MediaTopBarHidden()
	default:
		return true
	}
}

// dockVisibleFor 决定底部 Dock 是否显示：只有普通状态才显示，
// 手动覆盖（Ctrl+Alt+B）与顶栏一致地优先于策略。
func dockVisibleFor(policy Policy, manual manualMode) bool {
	switch manual {
	case manualForceShow:
		return true
	case manualForceHide:
		return false
	}
	return policy == PolicyNormal
}

func resetTimer(t *time.Timer, d time.Duration) <-chan time.Time {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
	return t.C
}

func stopTimer(t *time.Timer) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
}

// EvaluateForeground 读取前台窗口并返回策略判定结果。
// 所有输入都来自只读 Win32 查询，不注入、不 hook、不修改目标窗口。
func EvaluateForeground(cfg PolicyConfig) (Policy, ForegroundInfo) {
	info := ForegroundInfo{QUNS: queryUserNotificationState()}
	if info.QUNS == qunsRunningD3DFullScreen {
		// 独占全屏时前台窗口可能已经变成桌面，但 QUNS 仍能给出可靠信号。
		info.CoversMonitor = true
		return PolicyGameFullscreen, info
	}

	hwnd, _, _ := procGetForegroundWindow.Call()
	if hwnd == 0 {
		return PolicyNormal, info
	}
	info.ProcessName, info.Own, info.Ignored = inspectProcess(hwnd)
	if info.Own || info.Ignored {
		return PolicyNormal, info
	}
	if !isWindowVisible(hwnd) || isIconic(hwnd) || dwmCloaked(hwnd) != 0 {
		return PolicyNormal, info
	}
	info.Zoomed = isZoomed(hwnd)
	style := windowLongPtr(hwnd, gwlStyle)
	info.HasCaption = style&wsCaption != 0

	frame, _ := dwmFrameBounds(hwnd)
	mon := monitorForWindow(hwnd)
	info.CoversMonitor = mon.Monitor.Right > mon.Monitor.Left && rectCovers(frame, mon.Monitor, 2)
	return DecidePolicy(info, cfg), info
}

func inspectProcess(hwnd uintptr) (name string, own, ignored bool) {
	var class [256]uint16
	n, err := windows.GetClassName(windows.HWND(hwnd), &class[0], int32(len(class)))
	if err == nil && n > 0 {
		if ignoredForegroundClass(windows.UTF16ToString(class[:n])) {
			return "", false, true
		}
	}

	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	if pid == 0 {
		return "", false, false
	}
	if pid == uint32(os.Getpid()) {
		return "", true, false
	}
	return processName(pid), false, false
}

func processName(pid uint32) string {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil || size == 0 {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(buf[:size]))
}

func queryUserNotificationState() uint32 {
	var state uint32
	ret, _, _ := procSHQueryUserNotificationState.Call(uintptr(unsafe.Pointer(&state)))
	if int32(ret) < 0 {
		return 0
	}
	return state
}

func ignoredForegroundClass(class string) bool {
	switch class {
	case "Progman", "WorkerW",
		"Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Shell_Experience",
		"TaskSwitcherWnd", "MultitaskingViewFrame", "XamlExplorerHostIslandWindow",
		"LockApp", "Windows.UI.Core.CoreWindow":
		return true
	default:
		return false
	}
}
