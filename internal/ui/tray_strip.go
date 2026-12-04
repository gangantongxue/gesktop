package desktopui

import (
	_ "embed"

	"gesktop/internal/tray"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/chevron-down.svg
var chevronDownSVG []byte

var iconChevronDown = ui.MustParseSVG(chevronDownSVG)

const (
	// trayItemPitch 是一个托盘位的横向占位：图标 17 加左右内边距 10，再加行内间距 2。
	trayItemPitch = 29
	// trayMaxVisible 是顶栏一次最多摆几个托盘位，再多就收进扩展列表。
	trayMaxVisible = 8
	// trayBarInset 是玻璃面板给顶栏留的左右内边距。
	trayBarInset = 8
	// trayClockGap 是托盘条与时钟之间必须留出的空隙，避免贴在一起。
	trayClockGap = 24
	// trayButtonsReserve 给右侧固定按钮（网络/音量/电池/设置/消息）预留的宽度。
	// 取得比实际宽：宁可少摆一个托盘图标，也不能让整行压到时钟上。
	trayButtonsReserve = 200
	// trayClockFallback 是时钟还没算出来时，右缘超出屏幕中线的距离。
	trayClockFallback = 90
)

// barWidth 返回顶栏宽度：优先用配置的屏宽，没配时用窗口实际宽度。
func (v *BarView) barWidth(c *ui.Context) float32 {
	if v.ScreenW > 0 {
		return v.ScreenW
	}
	w, _ := c.Size()
	return w
}

// estimateTextWidth 粗估文本宽度：全角字符按字号算，其余按半宽算。
// 顶栏只用它给托盘条留位置，差一两个字符不影响「不压到时钟」这条硬约束。
func estimateTextWidth(s string, size float32) float32 {
	var w float32
	for _, r := range s {
		if r > 0x2E7F {
			w += size
		} else {
			w += size * 0.55
		}
	}
	return w
}

// trayRoomWidth 返回给定屏宽下托盘条最多能摆几个位置（图标与下箭头各占一个）。
// 时钟右缘加上必须留的空隙、右侧按钮预留宽度之外，才轮到托盘条。
func (v *BarView) trayRoomWidth(screenW float32) int {
	if screenW <= 0 {
		screenW = v.ScreenW
	}
	if screenW <= 0 {
		return trayMaxVisible
	}
	clockRight := v.clockRight
	if clockRight <= 0 {
		clockRight = screenW/2 + trayClockFallback
	}
	avail := screenW - trayBarInset - clockRight - trayClockGap - trayButtonsReserve
	// 至少留一个位置给下箭头，最多摆 trayMaxVisible 个。
	return min(max(int(avail/trayItemPitch), 1), trayMaxVisible)
}

// trayRoom 是 trayRoomWidth 的窗口版本，在渲染时从实际窗口取屏宽。
func (v *BarView) trayRoom(c *ui.Context) int {
	return v.trayRoomWidth(v.barWidth(c))
}

// trayLists 把扫描到的图标分成两组：direct 直接画在顶栏，overflow 收进扩展弹层。
//
// 直接显示只认两类：配置里 Pinned 命中的，以及 Windows 里设为常驻的
// （IsPromoted，用户此刻在系统通知区一直能看到的那些）。Hidden 能把 Windows
// 常驻项压回扩展层，Off 则两处都不出现。room 是顶栏可用位置数；direct 超出时
// 把放不下的部分挪进 overflow，并给下箭头留出一个位置。
func (v *BarView) trayLists(room int) (direct, overflow []tray.Item) {
	cfg := v.Config.Tray
	direct = make([]tray.Item, 0, len(cfg.Pinned))
	overflow = make([]tray.Item, 0, len(v.TrayItems))
	for _, it := range v.TrayItems {
		switch {
		case it.MatchAny(cfg.Off):
			continue
		case it.MatchAny(cfg.Hidden):
			// 隐藏项只留在扩展层，包括 Windows 标为常驻的图标。
			overflow = append(overflow, it)
		case it.MatchAny(cfg.Pinned), it.Promoted:
			direct = append(direct, it)
		default:
			overflow = append(overflow, it)
		}
	}

	visible := min(len(direct), room)
	rest := make([]tray.Item, 0, len(direct)-visible+len(overflow))
	rest = append(rest, direct[visible:]...)
	rest = append(rest, overflow...)
	// 还有收不下的图标时要画下箭头，它自己也得占一个位置。
	if len(rest) > 0 && visible >= room && visible > 0 {
		visible--
		rest = append([]tray.Item{direct[visible]}, rest...)
	}
	return direct[:visible], rest
}

// TrayOverflow 返回扩展弹层应显示的图标：没有直接画在顶栏的那些。
// 弹层每帧调用它，应用启停或配置变化后不用重新打开。
func (v *BarView) TrayOverflow() []tray.Item {
	_, overflow := v.trayLists(v.trayRoomWidth(v.ScreenW))
	return overflow
}

// renderTrayStrip 在右区最左端画直接显示的托盘图标；还有别的图标时画下箭头。
// 必须在 renderClock 之后调用，托盘条要靠它算出来的时钟右缘留位置。
func (v *BarView) renderTrayStrip(c *ui.Context) {
	if !v.Config.Tray.Enabled || len(v.TrayItems) == 0 {
		return
	}
	direct, overflow := v.trayLists(v.trayRoom(c))
	if len(direct) == 0 && len(overflow) == 0 {
		return
	}
	for _, it := range direct {
		v.renderTrayIcon(c, it)
	}
	if len(overflow) > 0 {
		b := barButton(c, "展开托盘图标")
		b.Children(func() {
			ui.Image(c, iconChevronDown).Size(barIconSize, barIconSize)
		})
		if b.Clicked() && v.OnTrayExpand != nil {
			v.OnTrayExpand(b.Bounds())
		}
	}
}

// renderTrayIcon 画单个托盘图标：左键激活应用主窗口，右键弹有限菜单。
func (v *BarView) renderTrayIcon(c *ui.Context, it tray.Item) {
	tip := it.Label()
	b := barButton(c, tip).Description(tip)
	b.Children(func() {
		if it.Icon != nil {
			ui.Image(c, it.Icon).Size(barIconSize, barIconSize)
			return
		}
		// 图标还没解出来时先用进程名首字占位，避免空位闪一下。
		ui.Box(c).Size(barIconSize, barIconSize).Radius(4).
			Background(c.Theme().Surface).Justify(ui.Center).AlignItems(ui.Center).
			Children(func() {
				ui.Text(c, initial(it.Exe)).FontSize(11)
			})
	})
	if b.Clicked() && v.OnTrayOpen != nil {
		v.OnTrayOpen(it)
	}
	if b.RightClicked() && v.OnTrayMenu != nil {
		v.OnTrayMenu(it)
	}
}
