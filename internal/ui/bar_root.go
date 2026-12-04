package desktopui

import (
	_ "embed"
	"fmt"
	"time"

	"gesktop/internal/sysinfo"
	"gesktop/internal/topbar"
	"gesktop/internal/tray"
	"gesktop/internal/ui/components"
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo/ui"
)

// 顶栏图标只解析一次；所有图标使用 currentColor，自动跟随主题文字颜色。
//
//go:embed assets/menu-black.svg
var menuBlackSVG []byte

//go:embed assets/menu-white.svg
var menuWhiteSVG []byte

//go:embed assets/cpu.svg
var cpuSVG []byte

//go:embed assets/memory.svg
var memorySVG []byte

//go:embed assets/gpu.svg
var gpuSVG []byte

//go:embed assets/volume.svg
var volumeSVG []byte

//go:embed assets/volume-mute.svg
var volumeMuteSVG []byte

//go:embed assets/volume-low.svg
var volumeLowSVG []byte

//go:embed assets/volume-mid.svg
var volumeMidSVG []byte

//go:embed assets/wifi-1.svg
var wifi1SVG []byte

//go:embed assets/wifi-2.svg
var wifi2SVG []byte

//go:embed assets/wifi-3.svg
var wifi3SVG []byte

//go:embed assets/wifi-4.svg
var wifi4SVG []byte

//go:embed assets/wifi-off.svg
var wifiOffSVG []byte

//go:embed assets/ethernet.svg
var ethernetSVG []byte

//go:embed assets/network-off.svg
var networkOffSVG []byte

//go:embed assets/battery-empty.svg
var batteryEmptySVG []byte

//go:embed assets/battery-low.svg
var batteryLowSVG []byte

//go:embed assets/battery-mid.svg
var batteryMidSVG []byte

//go:embed assets/battery-full.svg
var batteryFullSVG []byte

//go:embed assets/battery-charging-empty.svg
var batteryChargingEmptySVG []byte

//go:embed assets/battery-charging-low.svg
var batteryChargingLowSVG []byte

//go:embed assets/battery-charging-full.svg
var batteryChargingFullSVG []byte

//go:embed assets/settings.svg
var settingsSVG []byte

//go:embed assets/bell.svg
var bellSVG []byte

//go:embed assets/bluetooth.svg
var bluetoothSVG []byte

//go:embed assets/display.svg
var displaySVG []byte

//go:embed assets/power.svg
var powerSVG []byte

//go:embed assets/chevron-right.svg
var chevronRightSVG []byte

//go:embed assets/chevron-left.svg
var chevronLeftSVG []byte

//go:embed assets/eye.svg
var eyeSVG []byte

//go:embed assets/eye-off.svg
var eyeOffSVG []byte

//go:embed assets/check.svg
var checkSVG []byte

//go:embed assets/close.svg
var closeSVG []byte

var (
	menuBlack = ui.MustParseSVG(menuBlackSVG)
	menuWhite = ui.MustParseSVG(menuWhiteSVG)
	iconCPU   = ui.MustParseSVG(cpuSVG)
	iconMem   = ui.MustParseSVG(memorySVG)
	iconGPU   = ui.MustParseSVG(gpuSVG)

	iconVolMute = ui.MustParseSVG(volumeMuteSVG)
	iconVolLow  = ui.MustParseSVG(volumeLowSVG)
	iconVolMid  = ui.MustParseSVG(volumeMidSVG)
	iconVolHigh = ui.MustParseSVG(volumeSVG)

	iconWiFi1      = ui.MustParseSVG(wifi1SVG)
	iconWiFi2      = ui.MustParseSVG(wifi2SVG)
	iconWiFi3      = ui.MustParseSVG(wifi3SVG)
	iconWiFi4      = ui.MustParseSVG(wifi4SVG)
	iconWiFiOff    = ui.MustParseSVG(wifiOffSVG)
	iconEthernet   = ui.MustParseSVG(ethernetSVG)
	iconNetworkOff = ui.MustParseSVG(networkOffSVG)

	iconBatteryEmpty         = ui.MustParseSVG(batteryEmptySVG)
	iconBatteryLow           = ui.MustParseSVG(batteryLowSVG)
	iconBatteryMid           = ui.MustParseSVG(batteryMidSVG)
	iconBatteryFull          = ui.MustParseSVG(batteryFullSVG)
	iconBatteryChargingEmpty = ui.MustParseSVG(batteryChargingEmptySVG)
	iconBatteryChargingLow   = ui.MustParseSVG(batteryChargingLowSVG)
	iconBatteryChargingFull  = ui.MustParseSVG(batteryChargingFullSVG)

	iconSet  = ui.MustParseSVG(settingsSVG)
	iconBell = ui.MustParseSVG(bellSVG)

	iconBluetooth    = ui.MustParseSVG(bluetoothSVG)
	iconDisplay      = ui.MustParseSVG(displaySVG)
	iconPower        = ui.MustParseSVG(powerSVG)
	iconChevronRight = ui.MustParseSVG(chevronRightSVG)
	iconChevronLeft  = ui.MustParseSVG(chevronLeftSVG)
	iconEye          = ui.MustParseSVG(eyeSVG)
	iconEyeOff       = ui.MustParseSVG(eyeOffSVG)
	iconCheck        = ui.MustParseSVG(checkSVG)
	iconClose        = ui.MustParseSVG(closeSVG)
)

const (
	// BarHeightDIP 是顶栏的逻辑高度，与 desktop.BarHeightDIP 保持一致。
	BarHeightDIP = 32

	barItemHeight  = 26
	barIconSize    = 17
	metricIconSize = 15
)

// BarView 是独立顶栏窗口的视图状态。
// ScreenW/ScreenH 是完整屏幕的 DIP 尺寸，用来从壁纸中裁出顶部一条；
// 只在主线程读写，不需要加锁。
type BarView struct {
	ScreenW float32
	ScreenH float32
	Config  topbar.Config

	// Snapshot 返回采样器的最新快照；由主线程调用。
	Snapshot func() sysinfo.Snapshot

	OnMenu          func(ui.Rect)
	OnCalendar      func(ui.Rect)
	OnWiFi          func(ui.Rect)
	OnVolume        func(ui.Rect)
	OnSettings      func(ui.Rect)
	OnNotifications func(ui.Rect)

	// TrayItems 是最近一次扫到的溢出托盘图标，由扫描器在主线程写入。
	TrayItems []tray.Item
	// OnTrayOpen 左键：激活托盘图标对应应用的主窗口。
	OnTrayOpen func(tray.Item)
	// OnTrayMenu 右键：弹出该图标的有限菜单。
	OnTrayMenu func(tray.Item)
	// OnTrayExpand 点下箭头：展开完整列表；参数是箭头按钮的锚点矩形。
	OnTrayExpand func(ui.Rect)

	// clockRight 是时钟右缘的屏幕 DIP 横坐标。时钟居中，托盘条必须停在它之外。
	clockRight float32
}

// Render 绘制壁纸顶部裁剪、液态玻璃顶栏以及左中右三组内容。
func (v *BarView) Render(c *ui.Context) {
	applyFont(c)

	width, height := v.ScreenW, v.ScreenH
	if width <= 0 || height <= 0 {
		width, height = c.Size()
		if height < BarHeightDIP {
			height = BarHeightDIP
		}
	}
	drawBackground(c, wallpaper.Current(), width, height)

	t := c.Theme()
	menuIcon := menuBlack
	if t.Dark {
		menuIcon = menuWhite
	}

	barSpec := barGlassSpec(10)

	ui.Column(c).Fill().Children(func() {
		components.GlassSurface(c, barSpec, func(c *ui.Context) {
			var snap sysinfo.Snapshot
			if v.Snapshot != nil {
				snap = v.Snapshot()
			}

			ui.Box(c).Fill().Children(func() {
				// 中部时钟：绝对居中，不随左右内容宽度变化而漂移。
				v.renderClock(c)

				// 左区：主菜单 + CPU / 内存 / GPU 指标。指标只读。
				ui.Row(c).Attach(ui.AnchorLeft, ui.AnchorLeft).
					Height(barItemHeight).AlignItems(ui.Center).Gap(2).Children(func() {
					menu := components.GlassIconButton(c, menuIcon, 22, "主菜单", "主菜单", ui.Start)
					if menu.Clicked() && v.OnMenu != nil {
						v.OnMenu(menu.Bounds())
					}
					if v.Config.Metrics.CPU {
						v.renderMetric(c, iconCPU, snap.CPU, "CPU 占用")
					}
					if v.Config.Metrics.Memory {
						v.renderMetric(c, iconMem, snap.Memory, "内存占用")
					}
					if v.Config.Metrics.GPU && snap.HasGPU {
						v.renderMetric(c, iconGPU, snap.GPU, "GPU 占用")
					}
				})

				// 右区：托盘溢出图标、网络、音量、电池、设置、消息。
				ui.Row(c).Attach(ui.AnchorRight, ui.AnchorRight).
					Height(barItemHeight).AlignItems(ui.Center).Gap(2).Children(func() {
					// 托盘条排在最左，位置紧贴时钟右侧；必须在 renderClock 之后。
					v.renderTrayStrip(c)

					network := networkIcon(snap)
					v.renderIcon(c, network, networkTooltip(snap), func(r ui.Rect) {
						if v.OnWiFi != nil {
							v.OnWiFi(r)
						}
					})

					volume := volumeIcon(snap.Volume, snap.Muted)
					v.renderIcon(c, volume, volumeTooltip(snap), func(r ui.Rect) {
						if v.OnVolume != nil {
							v.OnVolume(r)
						}
					})

					if snap.HasBattery {
						v.renderBattery(c, snap)
					}

					v.renderIcon(c, iconSet, "设置", func(r ui.Rect) {
						if v.OnSettings != nil {
							v.OnSettings(r)
						}
					})
					v.renderIcon(c, iconBell, "消息中心", func(r ui.Rect) {
						if v.OnNotifications != nil {
							v.OnNotifications(r)
						}
					})
				})
			})
		}).FillWidth().Height(BarHeightDIP).Radius(0, 0, 10, 10).Padding(0, 8).
			Justify(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(t.Border)
	})
}

// renderMetric 绘制「图标 + 整数百分比」指标项。指标只读，不响应点击。
func (v *BarView) renderMetric(c *ui.Context, icon *ui.SVG, value int, tooltip string) {
	ui.Row(c).Height(barItemHeight).Padding(0, 4).Shrink(0).
		AlignItems(ui.Center).Gap(3).Tooltip(fmt.Sprintf("%s %d%%", tooltip, value)).
		Children(func() {
			ui.Image(c, icon).Size(metricIconSize, metricIconSize)
			ui.Text(c, fmt.Sprintf("%d%%", value)).FontSize(12)
		})
}

// renderIcon 绘制单个图标按钮。
func (v *BarView) renderIcon(c *ui.Context, icon *ui.SVG, tooltip string, onClick func(ui.Rect)) {
	b := barButton(c, tooltip)
	b.Children(func() {
		ui.Image(c, icon).Size(barIconSize, barIconSize)
	})
	if b.Clicked() && onClick != nil {
		onClick(b.Bounds())
	}
}

// renderBattery 绘制电池图标与精确电量，不可点击。
// 顶栏窗口只有 32 DIP 高，tooltip 会被裁掉，因此百分比直接显示在图标旁。
func (v *BarView) renderBattery(c *ui.Context, snap sysinfo.Snapshot) {
	description := fmt.Sprintf("电量 %d%%", snap.Battery)
	if snap.BatteryCharging {
		description += "，正在充电"
	}
	icon := batteryIcon(snap.Battery, snap.BatteryCharging)
	ui.Row(c).Height(barItemHeight).Padding(0, 4).Shrink(0).
		AlignItems(ui.Center).Gap(3).Description(description).Children(func() {
		ui.Image(c, icon).Size(barIconSize, barIconSize)
		ui.Text(c, fmt.Sprintf("%d%%", snap.Battery)).FontSize(12)
	})
}

// renderClock 绘制居中的短格式日期时间。
func (v *BarView) renderClock(c *ui.Context) {
	cfg := v.Config.Clock
	label, tip := formatClock(cfg, time.Now())
	b := barButton(c, tip)
	b.Children(func() {
		ui.Text(c, label).FontSize(12)
	})
	b.Attach(ui.AnchorCenter, ui.AnchorCenter)
	// 时钟居中在屏幕中线上；记下它的右缘，托盘条据此给自己留位置。
	// barButton 左右各 5 DIP 内边距，所以按钮比文字宽 10。
	v.clockRight = v.barWidth(c)/2 + (estimateTextWidth(label, 12)+10)/2
	if b.Clicked() && v.OnCalendar != nil {
		v.OnCalendar(b.Bounds())
	}
}

// barButton 是顶栏上统一的薄按钮基底：悬停时轻微抬亮，无边框。
func barButton(c *ui.Context, tooltip string) ui.Element {
	b := ui.ButtonBase(c).Tooltip(tooltip).Padding(0, 5).Radius(7).
		Height(barItemHeight).Shrink(0).Justify(ui.Center)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b
}

func networkIcon(snap sysinfo.Snapshot) *ui.SVG {
	if !snap.NetworkUp || snap.NetworkKind == sysinfo.NetworkNone {
		return iconNetworkOff
	}
	switch snap.NetworkKind {
	case sysinfo.NetworkEthernet:
		return iconEthernet
	case sysinfo.NetworkWiFi:
		return wifiIcon(snap.WiFiSignal)
	default:
		return iconNetworkOff
	}
}

func wifiIcon(signal int) *ui.SVG {
	switch {
	case signal <= 25:
		return iconWiFi1
	case signal <= 50:
		return iconWiFi2
	case signal <= 75:
		return iconWiFi3
	default:
		return iconWiFi4
	}
}

func volumeIcon(volume int, muted bool) *ui.SVG {
	switch {
	case muted || volume <= 0:
		return iconVolMute
	case volume <= 33:
		return iconVolLow
	case volume <= 66:
		return iconVolMid
	default:
		return iconVolHigh
	}
}

// batteryIcon 按电量三档（0 / 1-33 / 34-66 / 67-100）选择竖版三格图标。
// 充电时中间格子固定显示闪电：0% 仅闪电，1-66% 底格填充，67-100% 底格+顶格填充
// （中间格子被闪电占用，1-33 与 34-66 视觉合并，精确电量由图标旁文本提供）。
func batteryIcon(percent int, charging bool) *ui.SVG {
	if charging {
		switch {
		case percent <= 0:
			return iconBatteryChargingEmpty
		case percent <= 66:
			return iconBatteryChargingLow
		default:
			return iconBatteryChargingFull
		}
	}
	switch {
	case percent <= 0:
		return iconBatteryEmpty
	case percent <= 33:
		return iconBatteryLow
	case percent <= 66:
		return iconBatteryMid
	default:
		return iconBatteryFull
	}
}

func networkTooltip(snap sysinfo.Snapshot) string {
	if !snap.NetworkUp || snap.NetworkKind == sysinfo.NetworkNone {
		return "无网络连接"
	}
	switch snap.NetworkKind {
	case sysinfo.NetworkEthernet:
		return "有线网络"
	case sysinfo.NetworkWiFi:
		if snap.WiFiSSID == "" {
			return fmt.Sprintf("WiFi（信号 %d%%）", snap.WiFiSignal)
		}
		return fmt.Sprintf("%s（信号 %d%%）", snap.WiFiSSID, snap.WiFiSignal)
	default:
		return "无网络连接"
	}
}

func volumeTooltip(snap sysinfo.Snapshot) string {
	if snap.Muted {
		return fmt.Sprintf("音量 %d%%（已静音）", snap.Volume)
	}
	return fmt.Sprintf("音量 %d%%", snap.Volume)
}

// formatClock 返回顶栏短标签与完整 tooltip。
func formatClock(cfg topbar.ClockConfig, now time.Time) (label, tooltip string) {
	shortDays := [...]string{"日", "一", "二", "三", "四", "五", "六"}
	fullDays := [...]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}

	hour, minute, second := now.Hour(), now.Minute(), now.Second()
	prefix := ""
	if cfg.Hour12 {
		if hour >= 12 {
			prefix = "下午"
			if hour > 12 {
				hour -= 12
			}
		} else {
			prefix = "上午"
		}
		if hour == 0 {
			hour = 12
		}
	}
	timeText := fmt.Sprintf("%02d:%02d", hour, minute)
	if cfg.Seconds {
		timeText += fmt.Sprintf(":%02d", second)
	}
	if prefix != "" {
		timeText = prefix + " " + timeText
	}

	wd := int(now.Weekday())
	if cfg.Format == "full" {
		label = fmt.Sprintf("周%s %d月%d日 %s", shortDays[wd], int(now.Month()), now.Day(), timeText)
	} else {
		label = fmt.Sprintf("%d/%d %s", int(now.Month()), now.Day(), timeText)
		if cfg.Weekday {
			label = shortDays[wd] + " " + label
		}
	}
	tooltip = fmt.Sprintf("%d年%d月%d日 %s %s", now.Year(), int(now.Month()), now.Day(), fullDays[wd], timeText)
	return label, tooltip
}
