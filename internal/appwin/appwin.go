// Package appwin 枚举正在运行的应用窗口，并负责激活、最小化、关闭与启动。
// Windows 实现放在 window_windows.go，其它平台提供可编译的空实现。
package appwin

import (
	"path/filepath"
	"strings"
	"unicode"
)

// Window 是一个顶层窗口。
type Window struct {
	Handle     uintptr
	Title      string
	Minimized  bool
	Foreground bool
}

// App 是同一个应用的一组顶层窗口，Windows 按 z 序从最前到最后排列。
type App struct {
	ID      string
	Name    string
	Path    string
	AUMID   string
	Windows []Window
}

// Running 报告该分组当前是否还有窗口。
func (a App) Running() bool { return len(a.Windows) > 0 }

// Top 返回 z 序最前的窗口。
func (a App) Top() (Window, bool) {
	if len(a.Windows) == 0 {
		return Window{}, false
	}
	return a.Windows[0], true
}

// DisplayName 返回适合图标提示的短应用名：可执行文件名去掉扩展名，
// 没有路径时退回 AUMID 的应用段。窗口标题会随文档变化，不适合当名字。
func DisplayName(path, aumid string) string {
	if p := strings.TrimSpace(path); p != "" {
		base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		if base != "" {
			r := []rune(base)
			r[0] = unicode.ToUpper(r[0])
			return string(r)
		}
	}
	a := strings.TrimSpace(aumid)
	if a == "" {
		return ""
	}
	if i := strings.LastIndexByte(a, '!'); i >= 0 {
		a = a[i+1:]
	}
	if i := strings.LastIndexByte(a, '.'); i >= 0 {
		a = a[i+1:]
	}
	return a
}
