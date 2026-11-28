package taskbar

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const stateVersion = 1

var errStateNotFound = errors.New("taskbar state file not found")

// WindowState 保存一个任务栏窗口在启动前的可见状态。
// 恢复时只恢复原本可见的窗口，避免把用户原本隐藏的任务栏强行显示出来。
type WindowState struct {
	Handle  uint64 `json:"hwnd"`
	Visible bool   `json:"visible"`
}

// Snapshot 是任务栏隐藏前的完整状态快照。
type Snapshot struct {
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

// ReadState 读取并校验状态文件。
func ReadState(path string) (Snapshot, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Snapshot{}, errStateNotFound
		}
		return Snapshot{}, fmt.Errorf("read taskbar state: %w", err)
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return Snapshot{}, fmt.Errorf("parse taskbar state: %w", err)
	}
	if err := s.validate(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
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
		return err
	}
	if isProcessAlive(s.OwnerPID) {
		return nil
	}
	if err := NewManager().Restore(s); err != nil {
		return fmt.Errorf("restore stale taskbar state: %w", err)
	}
	return RemoveState(path)
}
