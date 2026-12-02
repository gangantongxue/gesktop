//go:build windows

package system

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	// notificationsSettingsPath 下每个子键是一个通知来源（AUMID）。
	notificationsSettingsPath = `Software\Microsoft\Windows\CurrentVersion\Notifications\Settings`
	showBannerName            = "ShowBanner"
	wpnServicePrefix          = "WpnUserService"
)

// SuppressNotificationBanners 关闭所有已知通知来源的右下角横幅（ShowBanner=0）。
// 与全局 ToastEnabled 不同，横幅开关只隐藏弹出层，通知仍进入通知中心，
// UserNotificationListener 数据不受影响（已实测）。
//
// 每个来源的原值（“-” 表示原本不存在该值）记录到 bakPath 供还原；
// 幂等，可重复调用以覆盖新增来源；有实际改动时重启通知服务使设置生效。
// 返回是否有改动。
func SuppressNotificationBanners(bakPath string) (bool, error) {
	recorded, err := loadBannerBak(bakPath)
	if err != nil {
		return false, err
	}
	root, err := registry.OpenKey(registry.CURRENT_USER, notificationsSettingsPath,
		registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return false, fmt.Errorf("打开通知设置键: %w", err)
	}
	defer root.Close()
	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return false, fmt.Errorf("枚举通知来源: %w", err)
	}

	changed := false
	var firstErr error
	for _, name := range names {
		if _, done := recorded[name]; done {
			continue
		}
		sk, err := registry.OpenKey(root, name, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			continue // 个别来源无权限时跳过，不阻断其余
		}
		orig := "-" // 默认：值不存在
		if v, _, err := sk.GetIntegerValue(showBannerName); err == nil {
			orig = strconv.FormatUint(v, 10)
		} else if !errors.Is(err, registry.ErrNotExist) {
			sk.Close()
			continue
		}
		if orig != "0" {
			if err := sk.SetDWordValue(showBannerName, 0); err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("关闭 %s 横幅: %w", name, err)
				}
				sk.Close()
				continue
			}
			changed = true
		}
		sk.Close()
		recorded[name] = orig
	}
	if err := saveBannerBak(bakPath, recorded); err != nil {
		return changed, err
	}
	if changed {
		if err := restartWpnUserService(); err != nil {
			return changed, err
		}
	}
	return changed, firstErr
}

// RestoreNotificationBanners 按备份恢复各来源的横幅设置并重启通知服务。
func RestoreNotificationBanners(bakPath string) error {
	recorded, err := loadBannerBak(bakPath)
	if err != nil {
		return err
	}
	if len(recorded) == 0 {
		return nil
	}
	root, err := registry.OpenKey(registry.CURRENT_USER, notificationsSettingsPath,
		registry.ENUMERATE_SUB_KEYS|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("打开通知设置键: %w", err)
	}
	defer root.Close()

	var firstErr error
	for name, orig := range recorded {
		sk, err := registry.OpenKey(root, name, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("打开 %s: %w", name, err)
			}
			continue
		}
		if orig == "-" {
			if err := sk.DeleteValue(showBannerName); err != nil && !errors.Is(err, registry.ErrNotExist) {
				if firstErr == nil {
					firstErr = fmt.Errorf("删除 %s ShowBanner: %w", name, err)
				}
			}
		} else if v, convErr := strconv.ParseUint(orig, 10, 32); convErr == nil {
			if err := sk.SetDWordValue(showBannerName, uint32(v)); err != nil &&
				firstErr == nil {
				firstErr = fmt.Errorf("恢复 %s ShowBanner=%s: %w", name, orig, err)
			}
		}
		sk.Close()
	}
	if err := restartWpnUserService(); err != nil && firstErr == nil {
		firstErr = err
	}
	if firstErr == nil {
		// 全部恢复成功后清空备份，避免重复还原已回滚的条目。
		_ = os.WriteFile(bakPath, nil, 0o600)
	}
	return firstErr
}

// loadBannerBak 读取备份文件，每行 “来源=原值”，原值 “-” 表示原本不存在。
func loadBannerBak(bakPath string) (map[string]string, error) {
	data, err := os.ReadFile(bakPath)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取横幅备份: %w", err)
	}
	entries := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			entries[k] = v
		}
	}
	return entries, nil
}

// saveBannerBak 整体重写备份文件（已有记录 + 新增记录）。
func saveBannerBak(bakPath string, entries map[string]string) error {
	var b strings.Builder
	for name, orig := range entries {
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(orig)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(bakPath, []byte(b.String()), 0o600); err != nil {
		return fmt.Errorf("写入横幅备份: %w", err)
	}
	return nil
}

// restartWpnUserService 重启当前用户的通知推送服务，使 ShowBanner 变更立即生效。
// 不能用 mgr.Connect：它请求 SC_MANAGER_ALL_ACCESS，非提权进程会被拒；
// 这里用最小权限直连 SCM，逐个尽力重启带前缀的 per-user 服务。
func restartWpnUserService() error {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT|windows.SC_MANAGER_ENUMERATE_SERVICE)
	if err != nil {
		return fmt.Errorf("连接服务管理器: %w", err)
	}
	defer windows.CloseServiceHandle(scm)

	names, err := listServiceNames(scm)
	if err != nil {
		return fmt.Errorf("枚举服务: %w", err)
	}
	var firstErr error
	for _, name := range names {
		if !strings.HasPrefix(name, wpnServicePrefix) {
			continue
		}
		if err := restartService(scm, name); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// listServiceNames 枚举 SCM 中的全部服务名（无查询权限的服务被静默跳过）。
func listServiceNames(scm windows.Handle) ([]string, error) {
	var bytesNeeded, servicesReturned uint32
	var buf []byte
	for {
		var p *byte
		if len(buf) > 0 {
			p = &buf[0]
		}
		err := windows.EnumServicesStatusEx(scm, windows.SC_ENUM_PROCESS_INFO,
			windows.SERVICE_WIN32, windows.SERVICE_STATE_ALL,
			p, uint32(len(buf)), &bytesNeeded, &servicesReturned, nil, nil)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.ERROR_MORE_DATA) || bytesNeeded <= uint32(len(buf)) {
			return nil, err
		}
		buf = make([]byte, bytesNeeded)
	}
	if servicesReturned == 0 {
		return nil, nil
	}
	entries := unsafe.Slice((*windows.ENUM_SERVICE_STATUS_PROCESS)(unsafe.Pointer(&buf[0])), int(servicesReturned))
	names := make([]string, 0, len(entries))
	for i := range entries {
		names = append(names, windows.UTF16PtrToString(entries[i].ServiceName))
	}
	return names, nil
}

// restartService 停止并重新启动单个服务，停止最多等待 3 秒。
func restartService(scm windows.Handle, name string) error {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	h, err := windows.OpenService(scm, namePtr,
		windows.SERVICE_QUERY_STATUS|windows.SERVICE_STOP|windows.SERVICE_START)
	if err != nil {
		return fmt.Errorf("打开 %s: %w", name, err)
	}
	defer windows.CloseServiceHandle(h)

	if state, qErr := serviceState(h); qErr == nil && state != windows.SERVICE_STOPPED {
		var st windows.SERVICE_STATUS
		if err := windows.ControlService(h, windows.SERVICE_CONTROL_STOP, &st); err != nil {
			return fmt.Errorf("停止 %s: %w", name, err)
		}
		for range 30 {
			state, qErr := serviceState(h)
			if qErr != nil || state == windows.SERVICE_STOPPED {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if err := windows.StartService(h, 0, nil); err != nil &&
		!errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
		return fmt.Errorf("启动 %s: %w", name, err)
	}
	return nil
}

// serviceState 返回服务当前状态。
func serviceState(h windows.Handle) (uint32, error) {
	var p windows.SERVICE_STATUS_PROCESS
	var needed uint32
	if err := windows.QueryServiceStatusEx(h, windows.SC_STATUS_PROCESS_INFO,
		(*byte)(unsafe.Pointer(&p)), uint32(unsafe.Sizeof(p)), &needed); err != nil {
		return 0, err
	}
	return p.CurrentState, nil
}
