package desktopui

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"gesktop/internal/bluetooth"
	"gesktop/internal/netinfo"
	"gesktop/internal/notify"
	"gesktop/internal/sysinfo"
	"gesktop/internal/system"
	"gesktop/internal/topbar"
	"gesktop/internal/tray"

	"github.com/egoist/mygo/ui"
)

// panelRoot 统一弹层内容根容器的内边距与间距，避免各面板单独维护导致不一致。
func panelRoot(c *ui.Context, children func()) {
	ui.Column(c).Fill().Padding(26, 14, 18, 14).Gap(10).Children(children)
}

// 扩展托盘弹层的图标网格参数：8 列、28 DIP 的格子，小图标不抢视觉。
const (
	trayPopupColumns = 8
	trayPopupTile    = 28
	trayPopupGap     = 6
	trayPopupIcon    = 20
)

// BuildTrayOverflow 返回扩展托盘弹层的构建函数：小图标网格，而不是文字列表。
// items 每帧重新读取，应用启停或固定状态变化后弹层内容自动更新。
func BuildTrayOverflow(items func() []tray.Item, onOpen, onMenu func(tray.Item)) func(*ui.Context) {
	return func(c *ui.Context) {
		list := items()
		ui.Column(c).Fill().Padding(14).Children(func() {
			if len(list) == 0 {
				secondaryText(c, "没有可显示的托盘图标", 11)
				return
			}
			ui.Scroll(c).FillWidth().MaxHeight(340).Scrollbars(false).Children(func() {
				ui.Column(c).FillWidth().Gap(trayPopupGap).Children(func() {
					for start := 0; start < len(list); start += trayPopupColumns {
						end := min(start+trayPopupColumns, len(list))
						ui.Row(c).FillWidth().Gap(trayPopupGap).Justify(ui.Center).Children(func() {
							for _, it := range list[start:end] {
								trayOverflowButton(c, it, onOpen, onMenu)
							}
						})
					}
				})
			})
		})
	}
}

// trayOverflowButton 画扩展弹层里的单个小图标：左键激活，右键弹有限菜单。
func trayOverflowButton(c *ui.Context, it tray.Item, onOpen, onMenu func(tray.Item)) {
	tip := it.Label()
	b := ui.ButtonBase(c).Key("tray-overflow:"+it.ID).
		Size(trayPopupTile, trayPopupTile).Radius(8).Padding(0).Shrink(0).
		Justify(ui.Center).AlignItems(ui.Center).
		Tooltip(tip).Description(tip)
	if b.Hovered() {
		if c.Theme().Dark {
			b.Background(ui.RGBA(255, 255, 255, 0.12))
		} else {
			b.Background(ui.RGBA(0, 0, 0, 0.06))
		}
	}
	b.Children(func() {
		if it.Icon != nil {
			ui.Image(c, it.Icon).Size(trayPopupIcon, trayPopupIcon).Radius(6)
			return
		}
		ui.Box(c).Size(trayPopupIcon, trayPopupIcon).Radius(6).
			Background(c.Theme().Surface).Justify(ui.Center).AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, initial(it.Exe)).FontSize(12)
			})
	})
	if b.Clicked() && onOpen != nil {
		onOpen(it)
	}
	if b.RightClicked() && onMenu != nil {
		onMenu(it)
	}
}

// BuildCalendar 返回日历弹层的内容构建函数。
func BuildCalendar() func(*ui.Context) {
	date := time.Now()
	return func(c *ui.Context) {
		t := c.Theme()
		panelRoot(c, func() {
			ui.Text(c, "日历").FontSize(14).FontWeight(600).TextColor(t.Text)
			ui.Calendar(c, &date).FillWidth()
		})
	}
}

type quickSettingsPage uint8

const (
	quickPageMain quickSettingsPage = iota
	quickPageWiFi
	quickPageBluetooth
)

// BuildQuickSettings 返回快捷设置弹层的构建函数和清理函数。
func BuildQuickSettings(cfg topbar.QuickSettingsConfig, snapshot func() sysinfo.Snapshot, repaint func()) (func(*ui.Context), func()) {
	view := &quickSettingsView{
		cfg:      cfg,
		snapshot: snapshot,
		repaint:  repaint,
	}
	return view.render, view.stop
}

type quickSettingsView struct {
	cfg      topbar.QuickSettingsConfig
	snapshot func() sysinfo.Snapshot
	repaint  func()

	mu        sync.Mutex
	page      quickSettingsPage
	wifi      *WiFiPanel
	bt        *BluetoothPanel
	volume    volumeState
	btName    string
	btEnabled bool
	btPresent bool
	btKnown   bool
	btTried   bool
	err       string
}

type quickHeaderMatch struct{ page quickSettingsPage }

// quickPageFade 只做淡入淡出，不位移整页：详情页头部由 Match/Fly 单独做
// 横向扩张，页面容器再位移会让共享头部在过渡中先偏移再回位。
var quickPageFade = ui.ElementTransition{
	Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0}},
	// 只让颜色参与过渡；位置/尺寸立即跟随内容，避免 FitContent 改变高度时
	// 整页被当成布局动画重排，造成内容先偏移再回位。
	Colors: true,
	Enter:  &ui.Motion{},
	Exit:   &ui.Motion{},
}

func quickHeaderMorphFor(page quickSettingsPage) ui.ElementTransition {
	return ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.04}},
		Match:     quickHeaderMatch{page: page},
		Fly:       true,
	}
}

func (v *quickSettingsView) render(c *ui.Context) {
	snap := v.snapshot()

	v.mu.Lock()
	page := v.page
	v.mu.Unlock()

	switch page {
	case quickPageWiFi:
		v.mu.Lock()
		wifi := v.wifi
		v.mu.Unlock()
		if wifi != nil {
			ui.Column(c.Key("quick-wifi-page")).Fill().Transition(quickPageFade).Children(func() {
				wifi.SetHeaderTransition(quickHeaderMorphFor(quickPageWiFi))
				wifi.Build(c)
			})
			return
		}
		v.setPage(quickPageMain)
	case quickPageBluetooth:
		v.mu.Lock()
		bt := v.bt
		v.mu.Unlock()
		if bt != nil {
			ui.Column(c.Key("quick-bt-page")).Fill().Transition(quickPageFade).Children(func() {
				bt.SetHeaderTransition(quickHeaderMorphFor(quickPageBluetooth))
				bt.Build(c)
			})
			return
		}
		v.setPage(quickPageMain)
	}

	// 主页也放进带 Key 的页面容器：返回时与详情页同层淡入淡出，
	// 共享头部则从详情页飞回原来的 tile。
	ui.Column(c.Key("quick-main-page")).Fill().Transition(quickPageFade).Children(func() {
		v.renderMain(c, snap)
	})
}

func (v *quickSettingsView) renderMain(c *ui.Context, snap sysinfo.Snapshot) {
	t := c.Theme()
	v.startBluetoothProbe()

	v.mu.Lock()
	btName, btEnabled, btPresent, btKnown, errText := v.btName, v.btEnabled, v.btPresent, v.btKnown, v.err
	v.mu.Unlock()

	// 顶部比左右多留一点：首行贴着面板上沿时视觉太挤。
	panelRoot(c, func() {
		// 第一行：WiFi 与蓝牙并排，整卡颜色表示开关状态。
		ui.Row(c).FillWidth().Gap(8).Children(func() {
			wifiTitle, wifiSubtitle := "WiFi", "未连接"
			switch {
			case !snap.WiFiEnabled:
				wifiSubtitle = "已关闭"
			case snap.WiFiSSID != "":
				wifiTitle = snap.WiFiSSID
				wifiSubtitle = "已连接"
			default:
				wifiSubtitle = "未连接"
			}
			tileWiFiIcon := iconWiFiOff
			if snap.WiFiEnabled {
				tileWiFiIcon = iconWiFi4
				if snap.WiFiSSID != "" {
					tileWiFiIcon = wifiIcon(snap.WiFiSignal)
				}
			}
			v.quickTile(c, tileWiFiIcon, wifiTitle, wifiSubtitle, snap.WiFiEnabled, true,
				func() { v.toggleWiFi(!snap.WiFiEnabled) },
				func() { v.openWiFi() }, quickHeaderMorphFor(quickPageWiFi))

			btTitle, btSubtitle := "蓝牙", "未知"
			switch {
			case !btKnown:
				btSubtitle = "正在读取"
			case !btPresent:
				btSubtitle = "未检测到"
			case !btEnabled:
				btSubtitle = "已关闭"
			case btName != "":
				btTitle = btName
				btSubtitle = "已连接"
			default:
				btSubtitle = "已开启"
			}
			var openBluetooth func()
			if btPresent {
				openBluetooth = func() { v.openBluetooth() }
			}
			v.quickTile(c, iconBluetooth, btTitle, btSubtitle, btEnabled, btPresent,
				func() {
					if btKnown && btPresent {
						v.toggleBluetooth(!btEnabled)
					}
				}, openBluetooth, quickHeaderMorphFor(quickPageBluetooth))
		})

		// 第二部分：音量瓦片，蓝色区域表示音量大小。
		if v.cfg.Volume {
			volumeTile(c, snap, &v.volume)
		}

		if errText != "" {
			secondaryText(c, errText, 11)
		}

		ui.Divider(c).TextColor(t.Border)
		secondaryText(c, "系统", 11)
		settingsGrid(c, []settingsItem{
			{icon: iconDisplay, label: "显示", page: "display"},
			{icon: iconVolHigh, label: "声音", page: "sound"},
			{icon: iconPower, label: "电源", page: "power"},
			{icon: iconBell, label: "通知", page: "notifications"},
			{icon: iconSet, label: "设置", page: ""},
		})
	})
}

// quickTile 是快捷设置里的开关卡片：整卡颜色表示开关，右上角小按钮进详情页。
// 开启态用半透明蓝色渐变叠在玻璃面板上，背景仍能透出，形成蓝色液态玻璃观感。
func (v *quickSettingsView) quickTile(c *ui.Context, icon *ui.SVG, title, subtitle string, on, enabled bool, onToggle, onOpen func(), headerTransition ui.ElementTransition) {
	t := c.Theme()
	var border ui.Color
	switch {
	case on:
		border = ui.RGBA(255, 255, 255, 0.45)
	case t.Dark:
		border = ui.RGBA(255, 255, 255, 0.14)
	default:
		border = ui.RGBA(0, 0, 0, 0.10)
	}

	tile := ui.Box(c).Grow(1).Height(56).Radius(14).BorderWidth(1).BorderColor(border)
	if headerTransition.Match != nil || headerTransition.Enter != nil || headerTransition.Exit != nil || headerTransition.Duration != 0 || headerTransition.Animation != nil || headerTransition.Fly || headerTransition.Size || headerTransition.Colors || headerTransition.Shadows || headerTransition.Height {
		tile.Transition(headerTransition)
	}
	if on {
		// 180° 从上到下：顶部更实、底部更透，边缘留出玻璃高光。
		tile.Gradient(t.Accent.Alpha(0.58), t.Accent.Alpha(0.32), 180)
	} else if t.Dark {
		tile.Background(ui.RGBA(255, 255, 255, 0.07))
	} else {
		tile.Background(ui.RGBA(0, 0, 0, 0.04))
	}

	tile.Children(func() {
		// 右侧要给竖直居中的详情按钮留位，否则标题会压到箭头下面。
		main := ui.ButtonBase(c).Fill().Radius(14).Justify(ui.Start)
		if onOpen != nil {
			main.Padding(10, 44, 10, 12)
		} else {
			main.Padding(10, 12)
		}
		if main.Hovered() && enabled {
			switch {
			case on:
				main.Background(ui.RGBA(255, 255, 255, 0.14))
			case t.Dark:
				main.Background(ui.RGBA(255, 255, 255, 0.10))
			default:
				main.Background(ui.RGBA(0, 0, 0, 0.06))
			}
		}
		main.Children(func() {
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Image(c, icon).Size(22, 22).TextColor(t.Text)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(t.Text).
						SingleLine().Ellipsis("…")
					sub := ui.Text(c, subtitle).FontSize(11).TextColor(t.Text).SingleLine().Ellipsis("…")
					if on {
						sub.Opacity(0.78)
					} else {
						sub.Opacity(0.6)
					}
				})
			})
		})
		if main.Clicked() && enabled && onToggle != nil {
			onToggle()
		}
		if onOpen != nil {
			// 贴右边缘、垂直居中：锚点用 AnchorRight（横向最右、纵向居中），
			// 再用 Right 往左留出边距，避免压住标题文字。
			open := ui.ButtonBase(c).Size(28, 28).Radius(8).Justify(ui.Center).
				Attach(ui.AnchorRight, ui.AnchorRight).Right(8).
				Tooltip("详细信息")
			if open.Hovered() {
				switch {
				case on:
					open.Background(ui.RGBA(255, 255, 255, 0.22))
				case t.Dark:
					open.Background(ui.RGBA(255, 255, 255, 0.12))
				default:
					open.Background(ui.RGBA(0, 0, 0, 0.08))
				}
			}
			open.Children(func() {
				ui.Image(c, iconChevronRight).Size(15, 15).TextColor(t.Text)
			})
			if open.Clicked() && enabled {
				onOpen()
			}
		}
	})
}

// settingsItem 是底部设置网格的一项。
type settingsItem struct {
	icon  *ui.SVG
	label string
	page  string
}

// settingsGrid 按每行最多三个排布设置入口；最后一行不足三个时，
// 直接由现有按钮平分整行，不补占位。
func settingsGrid(c *ui.Context, items []settingsItem) {
	const cols = 3
	for i := 0; i < len(items); i += cols {
		end := min(i+cols, len(items))
		row := items[i:end]
		ui.Row(c).FillWidth().Height(58).Gap(8).Children(func() {
			for _, item := range row {
				settingsGridButton(c, item.icon, item.label, item.page)
			}
		})
	}
}

// settingsGridButton 是「图标在上、文字在下」的设置入口按钮，不再带右侧箭头。
func settingsGridButton(c *ui.Context, icon *ui.SVG, label, page string) {
	t := c.Theme()
	b := ui.ButtonBase(c).Grow(1).Height(58).Radius(12).Padding(6, 4)
	if b.Hovered() {
		if t.Dark {
			b.Background(ui.RGBA(255, 255, 255, 0.10))
		} else {
			b.Background(ui.RGBA(0, 0, 0, 0.06))
		}
	}
	b.Children(func() {
		ui.Column(c).Fill().Gap(5).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Image(c, icon).Size(19, 19).TextColor(t.Text)
			ui.Text(c, label).FontSize(11).TextColor(t.Text)
		})
	})
	if b.Clicked() {
		_ = system.OpenSettings(page)
	}
}

func (v *quickSettingsView) toggleWiFi(enable bool) {
	go func() {
		if err := netinfo.SetWiFiEnabled(enable); err != nil {
			v.setErr(err.Error())
			return
		}
		time.Sleep(time.Second)
		v.setErr("")
	}()
}

func (v *quickSettingsView) toggleBluetooth(enable bool) {
	go func() {
		if err := bluetooth.SetEnabled(enable); err != nil {
			v.setErr(err.Error())
			return
		}
		time.Sleep(time.Second)
		v.setErr("")
		v.probeBluetooth()
	}()
}

func (v *quickSettingsView) openWiFi() {
	v.mu.Lock()
	if v.wifi == nil {
		v.wifi = NewWiFiPanel(v.snapshot, v.repaint, func() {
			v.mu.Lock()
			v.page = quickPageMain
			v.mu.Unlock()
			v.repaint()
		}, true)
	}
	v.wifi.SetHeaderTransition(quickHeaderMorphFor(quickPageWiFi))
	v.page = quickPageWiFi
	v.mu.Unlock()
	v.repaint()
}

func (v *quickSettingsView) openBluetooth() {
	v.mu.Lock()
	if v.bt == nil {
		v.bt = NewBluetoothPanel(v.repaint, func() {
			v.mu.Lock()
			v.page = quickPageMain
			v.mu.Unlock()
			go v.probeBluetooth()
			v.repaint()
		}, true)
	}
	v.bt.SetHeaderTransition(quickHeaderMorphFor(quickPageBluetooth))
	v.page = quickPageBluetooth
	v.mu.Unlock()
	v.repaint()
}

func (v *quickSettingsView) setPage(page quickSettingsPage) {
	v.mu.Lock()
	v.page = page
	v.mu.Unlock()
	v.repaint()
}

func (v *quickSettingsView) setErr(text string) {
	v.mu.Lock()
	v.err = text
	v.mu.Unlock()
	v.repaint()
}

func (v *quickSettingsView) startBluetoothProbe() {
	v.mu.Lock()
	if v.btTried {
		v.mu.Unlock()
		return
	}
	v.btTried = true
	v.mu.Unlock()
	go v.probeBluetooth()
}

func (v *quickSettingsView) probeBluetooth() {
	enabled, present, _ := bluetooth.State()
	name := ""
	if present && enabled {
		if devices, err := bluetooth.Devices(); err == nil {
			for _, device := range devices {
				if device.Connected {
					name = device.Name
					break
				}
			}
		}
	}
	v.mu.Lock()
	v.btEnabled, v.btPresent, v.btKnown, v.btName = enabled, present, true, name
	v.mu.Unlock()
	v.repaint()
}

func (v *quickSettingsView) stop() {
	v.mu.Lock()
	wifi, bt := v.wifi, v.bt
	v.wifi, v.bt = nil, nil
	v.mu.Unlock()
	if wifi != nil {
		wifi.Stop()
	}
	if bt != nil {
		bt.Stop()
	}
}

// BuildNotifications 返回消息中心弹层的构建函数与清理函数：
// 打开时启动（幂等）系统通知监听并订阅重绘，关闭时取消订阅。
func BuildNotifications(repaint func()) (func(*ui.Context), func()) {
	// 先订阅再启动，避免初始快照发布时漏掉本次重绘。
	cancel := notify.Default.Subscribe(repaint)
	notify.Default.Start()
	return renderNotifications, cancel
}

// renderNotifications 无通知时只显示一行小字；有通知时以手机风格列出，
// 提供单条删除与清空，不提供跳转设置的入口。
func renderNotifications(c *ui.Context) {
	items := notify.Default.Snapshot()
	panelRoot(c, func() {
		if len(items) == 0 {
			if notify.Default.Status() == notify.StatusDenied {
				secondaryText(c, "无法读取通知", 11)
				return
			}
			secondaryText(c, "没有通知", 11)
			return
		}
		// 列表头：条目数与清空入口。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			secondaryText(c, fmt.Sprintf("%d 条通知", len(items)), 11)
			ui.Spacer(c)
			actionButton(c, "清空", func() { notify.Default.Clear() })
		})
		ui.Scroll(c).FillWidth().MaxHeight(320).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, item := range items {
					notificationRow(c, item)
				}
			})
		})
	})
}

// notifIconCache 按应用缓存解码后的图标，只在主线程访问。
var notifIconCache = make(map[string]ui.ImageSource)

// notificationIcon 绘制 32×32 应用图标；无图标或解码失败时留同尺寸占位保持对齐。
func notificationIcon(c *ui.Context, item notify.Item) {
	const size = float32(32)
	key := item.AppID
	if key == "" {
		key = item.App
	}
	src, ok := notifIconCache[key]
	if !ok {
		// 解码失败也缓存 nil，避免每帧重试。
		src, _ = ui.DecodeImage(item.IconPNG)
		notifIconCache[key] = src
	}
	if src != nil {
		ui.Image(c, src).Size(size, size)
		return
	}
	// 无图标时用应用名首字母做头像式占位，避免空框像“未加载”。
	t := c.Theme()
	initial := "?"
	if r := []rune(strings.TrimSpace(item.App)); len(r) > 0 {
		initial = string(r[0])
	}
	ph := ui.Box(c).Size(size, size).Radius(8).Children(func() {
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, initial).FontSize(15).FontWeight(600).TextColor(t.Accent)
		})
	})
	ph.Background(t.Accent.Alpha(0.22))
}

// notificationRow 是手机风格的通知行：左侧应用图标，右侧上方小字为应用名称
// （右端带时间），下方是通知内容。整行点击跳转源应用，悬停出现删除按钮。
func notificationRow(c *ui.Context, item notify.Item) {
	t := c.Theme()
	row := ui.Box(c.Key(fmt.Sprintf("notif-%d", item.ID))).FillWidth().Radius(10)
	if t.Dark {
		row.Background(ui.RGBA(255, 255, 255, 0.06))
	} else {
		row.Background(ui.RGBA(0, 0, 0, 0.04))
	}
	row.Children(func() {
		// 整行作为跳转按钮，右侧给删除按钮留位。
		main := ui.ButtonBase(c).Fill().Radius(10).Justify(ui.Start).
			Padding(8, 38, 8, 10)
		if main.Hovered() && item.AppID != "" {
			if t.Dark {
				main.Background(ui.RGBA(255, 255, 255, 0.10))
			} else {
				main.Background(ui.RGBA(0, 0, 0, 0.06))
			}
		}
		main.Children(func() {
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
				notificationIcon(c, item)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).FillWidth().Children(func() {
						ui.Text(c, item.App).FontSize(11).TextColor(t.Text).Opacity(0.6).
							SingleLine().Ellipsis("…")
						ui.Spacer(c)
						ui.Text(c, notificationTime(item.Time)).FontSize(10).
							TextColor(t.Text).Opacity(0.45).Shrink(0)
					})
					if item.Title != "" {
						ui.Text(c, item.Title).FontSize(13).FontWeight(600).
							TextColor(t.Text).SingleLine().Ellipsis("…")
					}
					if item.Body != "" {
						ui.Text(c, item.Body).FontSize(12).TextColor(t.Text).Opacity(0.7).
							SingleLine().Ellipsis("…")
					}
				})
			})
		})
		if main.Clicked() && item.AppID != "" {
			_ = system.LaunchApp(item.AppID)
		}

		// 删除按钮只在悬停行时出现，避免常驻视觉噪音。
		if row.Hovered() {
			del := ui.ButtonBase(c).Size(26, 26).Radius(6).Justify(ui.Center).
				Attach(ui.AnchorRight, ui.AnchorCenter).Right(8).Tooltip("删除通知")
			if del.Hovered() {
				if t.Dark {
					del.Background(ui.RGBA(255, 255, 255, 0.16))
				} else {
					del.Background(ui.RGBA(0, 0, 0, 0.10))
				}
			}
			del.Children(func() {
				ui.Image(c, iconClose).Size(13, 13).TextColor(t.Text).Opacity(0.7)
			})
			if del.Clicked() {
				notify.Default.Remove(item.ID)
			}
		}
	})
}

// notificationTime 今天只显示时分，更早的补上日期。
func notificationTime(t time.Time) string {
	now := time.Now()
	if now.Year() == t.Year() && now.YearDay() == t.YearDay() {
		return t.Format("15:04")
	}
	return fmt.Sprintf("%d月%d日 %02d:%02d", int(t.Month()), t.Day(), t.Hour(), t.Minute())
}

// volumeState 让滑杆在系统回调到达前保持用户刚设置的位置，避免每帧被旧快照拉回。
type volumeState struct {
	level       float64
	muted       bool
	initialized bool
	touched     time.Time
}

func (s *volumeState) sync(snap sysinfo.Snapshot) {
	if !s.initialized {
		s.level, s.muted = float64(snap.Volume), snap.Muted
		s.initialized = true
		return
	}
	// 用户刚操作时以本地值为准；之后才接受外部音量变化。
	if time.Since(s.touched) > 1500*time.Millisecond {
		s.level, s.muted = float64(snap.Volume), snap.Muted
	}
}

// volumeTile 是音量瓦片，快捷设置与独立音量弹窗共用：整框与 WiFi 瓦片同风格，
// 蓝色区域表示音量大小，数字居中；左侧图标切换静音，右侧 > 打开声音设置，
// 点击或拖动瓦片按位置直接调节音量。
func volumeTile(c *ui.Context, snap sysinfo.Snapshot, state *volumeState) {
	t := c.Theme()
	state.sync(snap)

	// 显示音量：静音时视为 0（不显示静音前的数值），取消静音后恢复原音量。
	level := int(state.level + 0.5)
	if state.muted {
		level = 0
	}

	tile := ui.Box(c).FillWidth().Height(56).Radius(14).
		BorderWidth(1).BorderColor(ui.RGBA(255, 255, 255, 0.45))
	if t.Dark {
		tile.Background(ui.RGBA(255, 255, 255, 0.07))
	} else {
		tile.Background(ui.RGBA(0, 0, 0, 0.04))
	}

	tile.Children(func() {
		// 蓝色填充的宽度即音量百分比，渐变与快捷设置瓦片的开启态一致。
		ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).
			WidthPercent(float32(level)).Radius(14).PassThrough().
			Gradient(t.Accent.Alpha(0.58), t.Accent.Alpha(0.32), 180)

		// 交互层：按下/拖动按位置设值；聚焦时方向键同样可调。
		slider := ui.SliderBase(c, &state.level, 0, 100).Label("音量").Fill()
		changed := slider.Changed()
		pressed := slider.Pressed()
		if changed || pressed {
			state.touched = time.Now()
			// 静音时一按下就退出静音：点击位置恰好等于原音量时 Changed 不会触发。
			if state.muted {
				state.muted = false
				sysinfo.SetMuted(false)
			}
			if changed {
				sysinfo.SetVolume(int(state.level + 0.5))
			}
		}

		// 数字始终居中于整个框，随显示音量即时变化。
		ui.Text(c, fmt.Sprintf("%d%%", level)).FontSize(13).FontWeight(600).
			TextColor(t.Text).Attach(ui.AnchorCenter, ui.AnchorCenter).PassThrough()

		// 左侧图标与上方 WiFi 图标左对齐（瓦片内左边距 12），点击切换静音。
		tooltip := "静音"
		if state.muted {
			tooltip = "取消静音"
		}
		mute := ui.ButtonBase(c).Size(36, 36).Radius(8).Justify(ui.Center).
			Attach(ui.AnchorLeft, ui.AnchorLeft).Left(5).Tooltip(tooltip)
		if mute.Hovered() {
			mute.Background(ui.RGBA(255, 255, 255, 0.22))
		}
		mute.Children(func() {
			ui.Image(c, volumeIcon(level, state.muted)).Size(22, 22).TextColor(t.Text)
		})
		if mute.Clicked() {
			state.muted = !state.muted
			state.touched = time.Now()
			// 只切换静音标志、不清零系统音量：取消静音回到静音前的音量。
			sysinfo.SetMuted(state.muted)
		}

		open := ui.ButtonBase(c).Size(28, 28).Radius(8).Justify(ui.Center).
			Attach(ui.AnchorRight, ui.AnchorRight).Right(8).Tooltip("声音设置")
		if open.Hovered() {
			open.Background(ui.RGBA(255, 255, 255, 0.22))
		}
		open.Children(func() {
			ui.Image(c, iconChevronRight).Size(15, 15).TextColor(t.Text)
		})
		if open.Clicked() {
			_ = system.OpenSettings("sound")
		}
	})
}

// secondaryText 用主题文字色加透明度，保证在玻璃面板上也有足够对比度。
func secondaryText(c *ui.Context, text string, size float32) ui.Element {
	return ui.Text(c, text).FontSize(size).TextColor(c.Theme().Text).Opacity(0.62)
}

func actionButton(c *ui.Context, label string, onClick func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Padding(8, 10).Radius(8).Height(30).Shrink(0)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12).TextColor(t.Text)
	})
	if b.Clicked() && onClick != nil {
		onClick()
	}
}
