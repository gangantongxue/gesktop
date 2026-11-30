//go:build windows

package taskbar

import (
	"errors"
	"fmt"
	"log/slog"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	explorerAdvancedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	snapBarValue        = "EnableSnapBar"
	snapFlyoutValue     = "EnableSnapAssistFlyout"

	hwndBroadcast   = 0xFFFF
	wmSettingChange = 0x001A
	smtoAbortIfHung = 0x0002
)

var procSendMessageTimeoutW = user32.NewProc("SendMessageTimeoutW")

// snapshotSnapUI 读取 Windows 原生 Snap Layouts 的现有设置。
// 读取失败时返回 nil，调用方不能修改这些值，避免无法恢复。
func snapshotSnapUI() (*SnapUISettings, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, explorerAdvancedKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return nil, fmt.Errorf("open Explorer Advanced key: %w", err)
	}
	defer key.Close()

	snapBar, err := readDWORD(key, snapBarValue)
	if err != nil {
		return nil, err
	}
	flyout, err := readDWORD(key, snapFlyoutValue)
	if err != nil {
		return nil, err
	}
	return &SnapUISettings{EnableSnapBar: snapBar, EnableSnapAssistFlyout: flyout}, nil
}

func readDWORD(key registry.Key, name string) (RegistryDWORD, error) {
	value, _, err := key.GetIntegerValue(name)
	if err == nil {
		return RegistryDWORD{Exists: true, Value: uint32(value)}, nil
	}
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return RegistryDWORD{}, nil
	}
	return RegistryDWORD{}, fmt.Errorf("read %s: %w", name, err)
}

// applySnapUI 关闭顶部 Snap 布局条和最大化按钮的 Snap 布局浮层。
// 实际拖动/贴边行为仍保留，只移除原生布局选择界面。
func applySnapUI() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, explorerAdvancedKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Explorer Advanced key: %w", err)
	}
	defer key.Close()

	changed := false
	for _, name := range []string{snapBarValue, snapFlyoutValue} {
		current, _, err := key.GetIntegerValue(name)
		if err == nil && current == 0 {
			continue
		}
		if err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if err := key.SetDWordValue(name, 0); err != nil {
			return fmt.Errorf("disable %s: %w", name, err)
		}
		changed = true
	}
	if changed {
		notifySnapUIChanged()
	}
	return nil
}

// restoreSnapUI 恢复启动前的值；原本不存在的值会被删除，恢复 Windows 默认。
func restoreSnapUI(s *SnapUISettings) error {
	if s == nil {
		return nil
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, explorerAdvancedKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Explorer Advanced key: %w", err)
	}
	defer key.Close()

	changed := false
	restore := func(name string, original RegistryDWORD) error {
		if original.Exists {
			current, _, err := key.GetIntegerValue(name)
			if err == nil && current == uint64(original.Value) {
				return nil
			}
			if err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
				return fmt.Errorf("read %s: %w", name, err)
			}
			if err := key.SetDWordValue(name, original.Value); err != nil {
				return fmt.Errorf("restore %s: %w", name, err)
			}
			changed = true
			return nil
		}
		if _, _, err := key.GetIntegerValue(name); errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return nil
		}
		if err := key.DeleteValue(name); err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return fmt.Errorf("delete %s: %w", name, err)
		}
		changed = true
		return nil
	}
	if err := restore(snapBarValue, s.EnableSnapBar); err != nil {
		return err
	}
	if err := restore(snapFlyoutValue, s.EnableSnapAssistFlyout); err != nil {
		return err
	}
	if changed {
		notifySnapUIChanged()
	}
	return nil
}

func notifySnapUIChanged() {
	path := windows.StringToUTF16Ptr(explorerAdvancedKey)
	var result uintptr
	ret, _, callErr := procSendMessageTimeoutW.Call(
		hwndBroadcast,
		wmSettingChange,
		0,
		uintptr(unsafe.Pointer(path)),
		smtoAbortIfHung,
		500,
		uintptr(unsafe.Pointer(&result)),
	)
	if ret == 0 {
		slog.Warn("notify Snap UI setting change", "err", callErr)
	}
}
