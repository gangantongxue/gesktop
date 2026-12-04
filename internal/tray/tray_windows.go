//go:build windows

package tray

import (
	"cmp"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const notifyIconSettingsPath = `Control Panel\NotifyIconSettings`

// shellHosts 是 Windows 外壳和系统对话框的宿主进程。它们也会在通知区注册
// 图标（安全删除硬件、输入法、网络等），但不是用户应用，顶栏不展示。
var shellHosts = map[string]struct{}{
	"explorer.exe":                {},
	"rundll32.exe":                {},
	"dllhost.exe":                 {},
	"sihost.exe":                  {},
	"shellexperiencehost.exe":     {},
	"startmenuexperiencehost.exe": {},
	"searchhost.exe":              {},
	"textinputhost.exe":           {},
	"applicationframehost.exe":    {},
}

// List 读取通知区的托盘图标，按运行进程滤掉陈旧条目。
// 常驻项（IsPromoted=1）也会返回，并用 Item.Promoted 标记；
// 是否直接显示由顶栏配置决定。可以在后台线程调用；解码交给主线程的 Decode。
func List() ([]Item, error) {
	root, err := registry.OpenKey(registry.CURRENT_USER, notifyIconSettingsPath,
		registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer root.Close()

	names, err := root.ReadSubKeyNames(-1)
	if err != nil {
		return nil, err
	}
	running := runningExes()

	items := make([]Item, 0, len(names))
	for _, name := range names {
		k, err := registry.OpenKey(root, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path := resolvePath(readString(k, "ExecutablePath"))
		promoted := readInt(k, "IsPromoted") == 1
		tooltip := readString(k, "InitialTooltip")
		png, _, _ := k.GetBinaryValue("IconSnapshot")
		k.Close()

		// IsPromoted=1 是用户设为常驻通知区的图标，同样要收进来；
		// 顶栏会把常驻项默认直接显示，其余收进扩展弹层。
		if path == "" {
			continue
		}
		exe := strings.ToLower(filepath.Base(path))
		if !running[exe] {
			continue
		}
		if _, skip := shellHosts[exe]; skip {
			continue
		}
		items = append(items, Item{ID: name, Path: path, Exe: exe, Tooltip: tooltip, Promoted: promoted, PNG: png})
	}
	items = dedupe(items)
	slices.SortFunc(items, func(a, b Item) int {
		return cmp.Or(cmp.Compare(a.Label(), b.Label()), cmp.Compare(a.Exe, b.Exe))
	})
	return items, nil
}

// runningExes 返回当前在跑的进程文件名（小写集合）。
// 只比文件名不比完整路径：注册表里的路径未必和进程报告的一致，
// 而滤陈旧条目要的正是「这个 exe 还在不在」。
func runningExes() map[string]bool {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		slog.Warn("snapshot processes", "err", err)
		return nil
	}
	defer syscall.CloseHandle(snap)

	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	out := make(map[string]bool, 512)
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		out[strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))] = true
	}
	return out
}

// resolvePath 把 {GUID}\相对路径 还原成绝对路径。
func resolvePath(p string) string {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "{") {
		return p
	}
	end := strings.IndexByte(p, '}')
	if end < 0 {
		return p
	}
	id, err := windows.GUIDFromString(p[:end+1])
	if err != nil {
		return p
	}
	folder, err := windows.KnownFolderPath((*windows.KNOWNFOLDERID)(&id), windows.KF_FLAG_DEFAULT)
	if err != nil {
		slog.Debug("resolve known folder", "guid", p[:end+1], "err", err)
		return p
	}
	rest := strings.TrimPrefix(p[end+1:], `\`)
	if rest == "" {
		return folder
	}
	return filepath.Join(folder, rest)
}

func readString(k registry.Key, name string) string {
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

func readInt(k registry.Key, name string) uint64 {
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0
	}
	return v
}
