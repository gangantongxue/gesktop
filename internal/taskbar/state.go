package taskbar

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const (
	stateVersion = 2

	// modeWindow 是主路径：运行期间关闭 auto-hide，直接隐藏任务栏窗口，
	// 再由程序写主屏工作区。auto-hide 会在鼠标触底时重新显示任务栏，不能用它。
	modeWindow = "window"
	// modeAutoHide 是旧版主路径：由 Explorer 维护 auto-hide 工作区。仅用于兼容残留状态。
	modeAutoHide = "autohide"
	// modeSPI 是旧版兜底：由程序直接写主屏工作区。行为与 modeWindow 相同。
	modeSPI = "spi"
	// modeLegacy 用于兼容第一阶段只记录任务栏可见性的状态文件。
	modeLegacy = "legacy"
)

var errStateNotFound = errors.New("taskbar state file not found")

// Rect 使用 Win32 RECT 的字段顺序，便于状态文件与 Win32 之间直接对照。
type Rect struct {
	Left   int32 `json:"left"`
	Top    int32 `json:"top"`
	Right  int32 `json:"right"`
	Bottom int32 `json:"bottom"`
}

// Width 返回矩形宽度。
func (r Rect) Width() int32 { return r.Right - r.Left }

// Height 返回矩形高度。
func (r Rect) Height() int32 { return r.Bottom - r.Top }

// String 便于日志直接打印矩形。
func (r Rect) String() string {
	return fmt.Sprintf("[%d,%d,%d,%d](%dx%d)", r.Left, r.Top, r.Right, r.Bottom, r.Width(), r.Height())
}

// MonitorWorkArea 是单个显示器在启动前的工作区与 DPI 快照。
type MonitorWorkArea struct {
	Device  string `json:"device"`
	Primary bool   `json:"primary,omitempty"`
	Work    Rect   `json:"rcWork"`
	Monitor Rect   `json:"rcMonitor"`
	DPI     uint32 `json:"dpi"`
}

// RegistryDWORD 记录一个可选的 HKCU DWORD 原值。
// Exists 为 false 表示原值不存在，退出时应删除而不是写回默认值。
type RegistryDWORD struct {
	Exists bool   `json:"exists"`
	Value  uint32 `json:"value"`
}

// SnapUISettings 是 Windows 原生 Snap Layouts 相关设置的原值。
// nil 表示这次运行没有管理 Snap UI（兼容旧状态文件）。
type SnapUISettings struct {
	EnableSnapBar          RegistryDWORD `json:"enableSnapBar"`
	EnableSnapAssistFlyout RegistryDWORD `json:"enableSnapAssistFlyout"`
}

// WindowState 保存一个任务栏窗口在启动前的可见状态。
// 恢复时只恢复原本可见的窗口，避免把用户原本隐藏的任务栏强行显示出来。
type WindowState struct {
	Handle  uint64 `json:"hwnd"`
	Visible bool   `json:"visible"`
}

// TaskbarState 是主任务栏与副任务栏窗口快照。
type TaskbarState struct {
	Primary   WindowState   `json:"primary"`
	Secondary []WindowState `json:"secondary,omitempty"`
}

// Snapshot 是任务栏隐藏前的完整状态快照。
// Version 1 只保存任务栏句柄；Version 2 增加了 auto-hide、工作区和恢复模式。
type Snapshot struct {
	Version       int               `json:"version"`
	OwnerPID      int               `json:"ownerPid"`
	Mode          string            `json:"mode"`
	AutoHideState uint32            `json:"autoHideState"`
	Taskbar       TaskbarState      `json:"taskbar"`
	WorkAreas     []MonitorWorkArea `json:"workAreas,omitempty"`
	// SnapUI 为 nil 时表示旧状态文件没有管理过 Windows Snap UI。
	SnapUI    *SnapUISettings `json:"snapUI,omitempty"`
	CreatedAt time.Time       `json:"createdAt"`
}

// snapshotV1 是第一阶段的旧格式，只用于读取和迁移。
type snapshotV1 struct {
	Version   int           `json:"version"`
	OwnerPID  int           `json:"ownerPid"`
	Primary   WindowState   `json:"primary"`
	Secondary []WindowState `json:"secondaryTaskbars"`
	CreatedAt time.Time     `json:"createdAt"`
}

func (s Snapshot) validate() error {
	if s.Version != stateVersion {
		return fmt.Errorf("unsupported taskbar state version %d", s.Version)
	}
	if s.OwnerPID <= 0 {
		return errors.New("invalid owner pid in taskbar state")
	}
	switch s.Mode {
	case modeWindow, modeAutoHide, modeSPI, modeLegacy:
	default:
		return fmt.Errorf("unsupported taskbar state mode %q", s.Mode)
	}
	return nil
}

// WriteState 原子写入状态文件，避免 guard 被中途终止时读到半截 JSON。
func WriteState(path string, s Snapshot) error {
	if err := s.validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal taskbar state: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create taskbar state directory: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write taskbar state temp file: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		// 临时文件残留不会影响恢复，但清理失败不应覆盖原始错误。
		if removeErr := os.Remove(tmp); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove taskbar state temp file: %w", removeErr))
		}
		return fmt.Errorf("replace taskbar state file: %w", err)
	}
	return nil
}

// ReadState 读取并校验状态文件，同时兼容第一阶段的 v1 格式。
func ReadState(path string) (Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Snapshot{}, errStateNotFound
		}
		return Snapshot{}, fmt.Errorf("read taskbar state: %w", err)
	}
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return Snapshot{}, fmt.Errorf("parse taskbar state: %w", err)
	}
	switch header.Version {
	case stateVersion:
		var s Snapshot
		if err := json.Unmarshal(data, &s); err != nil {
			return Snapshot{}, fmt.Errorf("parse taskbar state: %w", err)
		}
		if err := s.validate(); err != nil {
			return Snapshot{}, err
		}
		return s, nil
	case 1:
		var old snapshotV1
		if err := json.Unmarshal(data, &old); err != nil {
			return Snapshot{}, fmt.Errorf("parse v1 taskbar state: %w", err)
		}
		// v1 没有修改 auto-hide 和工作区，只能恢复任务栏可见性。
		s := Snapshot{
			Version:   stateVersion,
			OwnerPID:  old.OwnerPID,
			Mode:      modeLegacy,
			Taskbar:   TaskbarState{Primary: old.Primary, Secondary: old.Secondary},
			CreatedAt: old.CreatedAt,
		}
		if err := s.validate(); err != nil {
			return Snapshot{}, fmt.Errorf("validate v1 taskbar state: %w", err)
		}
		return s, nil
	default:
		return Snapshot{}, fmt.Errorf("unsupported taskbar state version %d", header.Version)
	}
}

// RemoveState 删除状态文件；文件不存在视为已恢复。
func RemoveState(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove taskbar state: %w", err)
	}
	return nil
}

// RecoverStaleState 恢复上次异常退出遗留的任务栏状态。
// 如果记录的 owner 进程仍然存在，说明这是本次运行正在使用的状态，不能恢复。
func RecoverStaleState(path string) error {
	s, err := ReadState(path)
	if errors.Is(err, errStateNotFound) {
		return nil
	}
	if err != nil {
		return recoverCorruptState(path, err)
	}
	if isProcessAlive(s.OwnerPID) {
		return nil
	}
	if err := NewManager().Restore(s); err != nil {
		return fmt.Errorf("restore stale taskbar state: %w", err)
	}
	return RemoveState(path)
}

// usesSPIWorkArea 报告该模式是否由程序直接维护主屏工作区。
// auto-hide 模式交给 Explorer 计算，其余模式都需要程序写入。
func usesSPIWorkArea(mode string) bool {
	return mode == modeWindow || mode == modeSPI
}

// ApplyFullWorkAreaIfSPI 在程序维护工作区的模式（window/spi）下把主屏工作区设为整屏。
// 顶栏因游戏/视频全屏而注销 AppBar 后调用，保证屏幕底部和顶部都不留空。
// auto-hide 模式不需要，Explorer 会自动重算。
func ApplyFullWorkAreaIfSPI(path string) error {
	s, err := ReadState(path)
	if errors.Is(err, errStateNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !usesSPIWorkArea(s.Mode) {
		return nil
	}
	return applyFullPrimaryWorkArea()
}

// ApplyTopBarWorkAreaIfSPI 在程序维护工作区的模式（window/spi）下把主屏工作区顶部设到 topPx（顶栏底边），
// 让工作区也能为顶栏预留空间。auto-hide 模式不需要，AppBar 会让 Explorer 重算。
func ApplyTopBarWorkAreaIfSPI(path string, topPx int32) error {
	s, err := ReadState(path)
	if errors.Is(err, errStateNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !usesSPIWorkArea(s.Mode) {
		return nil
	}
	return applyTopPrimaryWorkArea(topPx)
}

// RestoreStateFile 用于 --restore：无论 owner 是否仍在运行都执行恢复。
// 用于用户手动救援，调用前应确认主实例已经退出，否则 guard 可能再次隐藏任务栏。
func RestoreStateFile(path string, force bool) error {
	s, err := ReadState(path)
	if errors.Is(err, errStateNotFound) {
		slog.Info("taskbar restore: no state file", "path", path)
		return nil
	}
	if err != nil {
		return recoverCorruptState(path, err)
	}
	if !force && isProcessAlive(s.OwnerPID) {
		slog.Warn("taskbar restore: owner is still running", "pid", s.OwnerPID)
		return nil
	}
	if force && isProcessAlive(s.OwnerPID) {
		slog.Warn("taskbar restore: restoring while owner is still running; close Gesktop afterwards", "pid", s.OwnerPID)
	}
	if err := NewManager().Restore(s); err != nil {
		return fmt.Errorf("restore taskbar state: %w", err)
	}
	if err := RemoveState(path); err != nil {
		return err
	}
	slog.Info("taskbar restore: restored", "path", path, "mode", s.Mode)
	return nil
}

// recoverCorruptState 在状态文件损坏时做最小安全恢复：显示任务栏并恢复主屏工作区。
// 原始错误会返回给调用方，让程序在保存现场后退出，而不是带着未知状态继续运行。
func recoverCorruptState(path string, cause error) error {
	slog.Error("taskbar state is corrupt; running fail-safe restore", "path", path, "err", cause)
	restoreErr := NewManager().FailSafe()
	removeErr := RemoveState(path)
	err := fmt.Errorf("taskbar state is corrupt: %w", cause)
	if restoreErr != nil {
		err = errors.Join(err, fmt.Errorf("fail-safe restore: %w", restoreErr))
	}
	if removeErr != nil {
		err = errors.Join(err, removeErr)
	}
	return err
}
