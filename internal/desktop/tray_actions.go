package desktop

import (
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gesktop/internal/appwin"
	"gesktop/internal/topbar"
	"gesktop/internal/tray"

	"github.com/egoist/mygo"
)

// findApp 找托盘图标对应的应用：先比完整路径，再退回比文件名。
// 注册表里的路径和进程报告的未必逐字相同，文件名是更稳的线索。
func findApp(it tray.Item) (appwin.App, bool) {
	apps := appwin.Apps()
	want := strings.ToLower(it.Path)
	if want != "" {
		if i := slices.IndexFunc(apps, func(a appwin.App) bool {
			return strings.ToLower(a.Path) == want
		}); i >= 0 {
			return apps[i], true
		}
	}
	base := strings.ToLower(it.Exe)
	if base == "" {
		return appwin.App{}, false
	}
	if i := slices.IndexFunc(apps, func(a appwin.App) bool {
		return a.Path != "" && strings.ToLower(filepath.Base(a.Path)) == base
	}); i >= 0 {
		return apps[i], true
	}
	return appwin.App{}, false
}

// OpenTrayApp 激活托盘图标对应应用的主窗口；没有窗口就启动它。
// 不向图标的消息窗口转发任何鼠标消息，所以走的是普通的窗口激活。
func OpenTrayApp(it tray.Item) {
	if app, ok := findApp(it); ok {
		appwin.Activate(app)
		return
	}
	if err := appwin.Launch(it.Path, ""); err != nil {
		slog.Warn("tray open", "path", it.Path, "err", err)
	}
}

// TrayMenu 弹出托盘图标的有限菜单：打开、固定/取消固定在顶栏、退出。
// 退出只能给它的顶层窗口发 WM_CLOSE，不转发原始托盘消息。
func TrayMenu(win *mygo.Window, it tray.Item, cfg topbar.TrayConfig, onPin func(tray.Item, bool)) {
	// Popup 会接管消息循环，丢到主线程的下一轮执行，不阻塞当前帧的渲染。
	go mygo.RunOnMain(func() {
		app, found := findApp(it)
		items := []*mygo.MenuItem{
			{
				ID:    "open",
				Label: "打开",
				Click: func(*mygo.MenuItem, *mygo.Window) { OpenTrayApp(it) },
			},
		}
		if onPin != nil {
			pinned := TrayShownDirect(it, cfg)
			label := "固定到顶栏"
			if pinned {
				label = "从顶栏移除"
			}
			items = append(items, &mygo.MenuItem{
				ID:    "pin",
				Label: label,
				Click: func(*mygo.MenuItem, *mygo.Window) { onPin(it, !pinned) },
			})
		}
		items = append(items, mygo.Separator())
		path := strings.TrimSpace(it.Path)
		if found || path != "" {
			items = append(items, &mygo.MenuItem{
				ID:    "quit",
				Label: "退出",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if found {
						// 先给窗口一个正常关闭的机会；有些应用会把关闭当作
						// 最小化到托盘，所以随后仍要确认进程真的退出了。
						appwin.Close(app)
					}
					if path == "" {
						return
					}
					go func() {
						time.Sleep(time.Second)
						// 已经退出的进程不会命中，返回的错误无需处理。
						if err := appwin.Quit(path); err != nil {
							slog.Debug("tray quit", "path", path, "err", err)
						}
					}()
				},
			})
		} else {
			// 既没有窗口也没有可执行路径，摆一个禁用项说明它不是坏了。
			items = append(items, &mygo.MenuItem{ID: "quit", Label: "退出", Disabled: true})
		}
		mygo.NewMenu(items).Popup(win)
	})
}

// TrayShownDirect 报告一个托盘图标当前是否直接显示在顶栏。
// 与 BarView.trayLists 的规则一致：Off、Hidden 都不算，Pinned 或 Windows 常驻才算。
func TrayShownDirect(it tray.Item, cfg topbar.TrayConfig) bool {
	if it.MatchAny(cfg.Off) || it.MatchAny(cfg.Hidden) {
		return false
	}
	return it.MatchAny(cfg.Pinned) || it.Promoted
}
