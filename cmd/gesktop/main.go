package main

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"gesktop/internal/desktop"
	"gesktop/internal/dock"
	"gesktop/internal/logging"
	"gesktop/internal/notify"
	"gesktop/internal/sysinfo"
	"gesktop/internal/system"
	"gesktop/internal/taskbar"
	"gesktop/internal/topbar"
	"gesktop/internal/tray"
	desktopui "gesktop/internal/ui"
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const guardFlag = "--taskbar-guard"

func main() {
	closeLog, err := logging.Setup()
	defer closeLog()
	if err != nil {
		slog.Warn("set up file logging", "err", err)
	}
	slog.Info("gesktop starting", "pid", os.Getpid(), "args", os.Args)

	if len(os.Args) > 1 && os.Args[1] == guardFlag {
		if err := taskbar.RunGuard(os.Args[2:]); err != nil {
			slog.Error("taskbar guard", "err", err)
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	args := os.Args[1:]
	if slices.Contains(args, "--restore") {
		if err := runRestore(); err != nil {
			slog.Error("restore taskbar state", "err", err)
			os.Exit(1)
		}
		return
	}
	safeMode := slices.Contains(args, "--safe-mode")
	if !acquireSingleInstance() {
		slog.Warn("another Gesktop instance is already running")
		notifyAlreadyRunning()
		return
	}
	runApp(safeMode)
}

func stateFilePath() (string, error) {
	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", fmt.Errorf("resolve user data directory: %w", err)
	}
	return filepath.Join(dataDir, "taskbar-guard.json"), nil
}

// runRestore 是 --restore 入口：不创建任何窗口，只恢复状态文件。
func runRestore() error {
	path, err := stateFilePath()
	if err != nil {
		return err
	}
	slog.Info("restore taskbar state from file", "path", path)
	return taskbar.RestoreStateFile(path, true)
}

// startBannerSuppression 在通知权限允许后关闭各来源的右下角横幅
// （ShowBanner=0：横幅隐藏但通知仍进通知中心，监听数据不受影响），
// 展示交给右上角卡片；权限被拒则确保设置被还原。
// 定期扫描以覆盖运行期间新增的通知来源。
func startBannerSuppression(dataDir string) {
	bakPath := filepath.Join(dataDir, "banner-suppress.bak")
	go func() {
		deadline := time.Now().Add(2 * time.Minute)
		for notify.Default.Status() == notify.StatusUnknown && time.Now().Before(deadline) {
			time.Sleep(300 * time.Millisecond)
		}
		if notify.Default.Status() != notify.StatusAllowed {
			if err := system.RestoreNotificationBanners(bakPath); err != nil {
				slog.Warn("restore notification banners", "err", err)
			}
			return
		}
		if changed, err := system.SuppressNotificationBanners(bakPath); err != nil {
			slog.Warn("suppress notification banners", "err", err)
		} else if changed {
			slog.Info("notification banners suppressed; top-right cards take over")
		}
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if _, err := system.SuppressNotificationBanners(bakPath); err != nil {
				slog.Debug("rescan notification banners", "err", err)
			}
		}
	}()
}

func runApp(safeMode bool) {
	var (
		controller      *taskbar.Controller
		appBar          *desktop.BarAppBar
		policy          *desktop.PolicyEngine
		popup           *desktop.PopupManager
		toasts          *desktop.ToastPresenter
		sampler         *sysinfo.Sampler
		bar             *mygo.Window
		dockWin         *mygo.Window
		dockCtl         *desktop.DockController
		trayScanner     *desktop.TrayScanner
		wallpaperWindow *mygo.Window
		quitting        atomic.Bool
	)
	barView := &desktopui.BarView{}

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting.Store(true)
		if policy != nil {
			policy.Stop()
		}
		if popup != nil {
			popup.Close()
		}
		if toasts != nil {
			toasts.Stop()
		}
		if sampler != nil {
			sampler.Stop()
		}
		if trayScanner != nil {
			trayScanner.Stop()
		}
		if dockCtl != nil {
			dockCtl.Stop()
		}
		// AppBar 必须在窗口销毁前注销，否则 Explorer 可能残留顶部工作区预留。
		if appBar != nil {
			appBar.Stop()
		}
	})
	mygo.App.OnQuitCanceled(func() {
		quitting.Store(false)
		slog.Warn("quit canceled after top bar policy stopped")
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if controller != nil {
			if err := controller.Restore(); err != nil {
				slog.Error("restore taskbar on quit", "err", err)
			}
		}
	})
	mygo.App.OnQuit(func() {
		if controller == nil {
			return
		}
		if err := controller.Restore(); err != nil {
			slog.Error("restore taskbar after run", "err", err)
		}
	})

	mygo.App.WhenReady(func() {
		dataDir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			slog.Error("resolve user data directory", "err", err)
			mygo.App.Quit()
			return
		}
		stateFile := filepath.Join(dataDir, "taskbar-guard.json")
		policyFile := filepath.Join(dataDir, "fullscreen-policy.json")

		mon, err := desktop.PrimaryMonitor()
		if err != nil {
			slog.Error("resolve primary monitor", "err", err)
			mygo.App.Quit()
			return
		}
		barView.ScreenW = mon.ScreenWidthDIP()
		barView.ScreenH = mon.ScreenHeightDIP()
		mygoDisplay := mygo.Screen.PrimaryDisplay()
		slog.Info("primary monitor",
			"device", mon.Device,
			"rect", mon.Monitor,
			"work", mon.Work,
			"dpi", mon.DPI,
			"mygoBounds", mygoDisplay.Bounds,
			"mygoWork", mygoDisplay.WorkArea,
			"mygoScale", mygoDisplay.ScaleFactor,
		)

		cfg := topbar.Load(dataDir)
		barView.Config = cfg

		dockCfg := dock.Load(dataDir)

		// 采样器在独立 goroutine 中运行，值变化时只让顶栏重绘。
		sampler = sysinfo.NewSampler(time.Duration(cfg.Metrics.IntervalMS)*time.Millisecond, func() {
			if bar != nil {
				bar.Invalidate()
			}
			if popup != nil {
				popup.Invalidate()
			}
		})
		barView.Snapshot = sampler.Snapshot
		sampler.Start()

		// 时钟按分钟边界重绘；开启秒时每秒重绘。
		go func() {
			for {
				now := time.Now()
				var next time.Time
				if cfg.Clock.Seconds {
					next = now.Truncate(time.Second).Add(time.Second)
				} else {
					next = now.Truncate(time.Minute).Add(time.Minute)
				}
				wait := time.Until(next)
				if wait < 100*time.Millisecond {
					wait = 100 * time.Millisecond
				}
				time.Sleep(wait)
				if quitting.Load() {
					return
				}
				mygo.RunOnMain(func() {
					if bar != nil {
						bar.Invalidate()
					}
				})
			}
		}()

		if !safeMode {
			controller, err = taskbar.StartController(stateFile, func(err error) {
				slog.Error("taskbar guard lost", "err", err)
				if !quitting.Load() {
					mygo.App.Quit()
				}
			})
			if err != nil {
				slog.Error("start taskbar guard", "err", err)
				mygo.App.Quit()
				return
			}
			slog.Info("taskbar guard ready", "stateFile", stateFile)
		}

		// 启动时同步读取一次系统背景；之后只由主菜单的「刷新背景」触发。
		if err := wallpaper.Refresh(); err != nil {
			slog.Warn("refresh wallpaper at startup", "err", err)
		}
		wallpaperWindow = desktop.NewWallpaperWindow(ui.View(desktopui.WallpaperRoot))

		menuActions := desktopui.MenuActions{
			RefreshWallpaper: func() {
				if err := wallpaper.Refresh(); err != nil {
					slog.Warn("refresh wallpaper", "err", err)
				}
				if wallpaperWindow != nil {
					wallpaperWindow.Invalidate()
				}
				if bar != nil {
					bar.Invalidate()
				}
				if dockWin != nil {
					dockWin.Invalidate()
				}
			},
			Quit: func() { mygo.App.Quit() },
		}

		bar = desktop.NewBarWindow(ui.View(barView.Render), mon)

		// Dock 是独立的置顶透明悬浮窗，不注册 AppBar、不预留工作区。
		dockView := &desktopui.DockView{}
		dockWin = desktop.NewDockWindow(ui.View(dockView.Render))
		dockCtl = desktop.NewDockController(dockWin, dockView, mon, dataDir, dockCfg)

		menuActions.DockEnabled = dockCtl.Enabled
		menuActions.ToggleDock = func() bool {
			dockCtl.SetEnabled(!dockCtl.Enabled())
			return dockCtl.Enabled()
		}

		popup = desktop.NewPopupManager(bar, menuActions, cfg, sampler.Snapshot, barView.ScreenW, barView.ScreenH)

		barView.OnMenu = func(r ui.Rect) { popup.Toggle(desktop.PopupMainMenu, r) }
		barView.OnCalendar = func(r ui.Rect) { popup.Toggle(desktop.PopupCalendar, r) }
		barView.OnWiFi = func(r ui.Rect) { popup.Toggle(desktop.PopupWiFi, r) }
		barView.OnVolume = func(r ui.Rect) { popup.Toggle(desktop.PopupVolume, r) }
		barView.OnSettings = func(r ui.Rect) { popup.Toggle(desktop.PopupQuickSettings, r) }
		barView.OnNotifications = func(r ui.Rect) { popup.Toggle(desktop.PopupNotifications, r) }

		// 托盘图标：Windows 里设为常驻的图标和配置 Pinned 直接显示，其余收进扩展弹层。
		toggleTrayPin := func(it tray.Item, pinned bool) {
			cfg := barView.Config
			if !cfg.Tray.SetPinned(it.Exe, pinned) {
				return
			}
			if err := topbar.Save(dataDir, cfg); err != nil {
				slog.Warn("save topbar tray pins", "err", err)
			}
			barView.Config = cfg
			if bar != nil {
				bar.Invalidate()
			}
			if popup != nil {
				popup.Invalidate()
			}
		}
		barView.OnTrayOpen = desktop.OpenTrayApp
		barView.OnTrayMenu = func(it tray.Item) {
			desktop.TrayMenu(bar, it, barView.Config.Tray, toggleTrayPin)
		}
		barView.OnTrayExpand = func(r ui.Rect) { popup.ToggleTrayOverflow(r) }
		popup.SetTraySource(
			func() []tray.Item { return barView.TrayOverflow() },
			desktop.OpenTrayApp,
			func(it tray.Item) {
				desktop.TrayMenu(bar, it, barView.Config.Tray, toggleTrayPin)
			},
		)
		trayScanner = desktop.NewTrayScanner(barView, bar, func() {
			if popup != nil {
				popup.Invalidate()
			}
		})
		trayScanner.Start()

		if safeMode {
			desktop.PlaceBarTop(bar, mon)
			bar.ShowInactive()
			// 安全模式只是不动任务栏；Dock 不注册 AppBar，照常可用。
			dockCtl.Start()
			slog.Info("safe mode: taskbar unchanged, AppBar not registered")
			return
		}

		// 右上角通知卡片：启动系统通知监听，权限允许后抑制右下角横幅。
		toasts = desktop.NewToastPresenter(bar, barView.ScreenW, barView.ScreenH)
		toasts.Start()
		startBannerSuppression(dataDir)

		// Dock 在 AppBar 之后启动：它不参与工作区预留，只跟随策略显隐。
		dockCtl.Start()

		appBar = desktop.NewBarAppBar(bar, desktop.AppBarCallbacks{
			OnHide: func() {
				if popup != nil {
					popup.Close()
				}
				if sampler != nil {
					sampler.Pause()
				}
			},
			OnScreenChanged: func(m desktop.Monitor) {
				barView.ScreenW = m.ScreenWidthDIP()
				barView.ScreenH = m.ScreenHeightDIP()
				if popup != nil {
					popup.SetScreenSize(barView.ScreenW, barView.ScreenH)
				}
				if toasts != nil {
					toasts.SetScreenSize(barView.ScreenW, barView.ScreenH)
				}
				if dockCtl != nil {
					dockCtl.SetMonitor(m)
				}
				bar.Invalidate()
			},
			OnShown: func(rc desktop.Rect) {
				if sampler != nil {
					sampler.Resume()
				}
				if err := taskbar.ApplyTopBarWorkAreaIfSPI(stateFile, rc.Bottom); err != nil {
					slog.Warn("apply SPI top bar work area", "err", err)
				}
			},
			OnFullscreen: func() {
				if policy != nil {
					policy.Trigger()
				}
			},
			OnHotkey: func() {
				if policy != nil {
					policy.ToggleManual()
				}
			},
		})
		if err := appBar.Start(); err != nil {
			slog.Error("start top bar AppBar", "err", err)
			mygo.App.Quit()
			return
		}
		policy, err = desktop.StartPolicyEngine(desktop.PolicyOptions{
			Bar:        appBar,
			ConfigPath: policyFile,
			Dock:       dockCtl,
			OnBarHidden: func() {
				if err := taskbar.ApplyFullWorkAreaIfSPI(stateFile); err != nil {
					slog.Warn("apply SPI full work area", "err", err)
				}
			},
		})
		if err != nil {
			slog.Error("start fullscreen policy", "err", err)
		}
	})

	if err := mygo.App.Run(); err != nil {
		slog.Error("run gesktop", "err", err)
	}
}
