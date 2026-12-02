package desktopui

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"gesktop/internal/bluetooth"

	"github.com/egoist/mygo/ui"
)

// BluetoothPanel 显示蓝牙开关、已配对设备与附近可配对设备。
// 状态只在面板打开、切换开关或用户操作时查询；扫描约 5 秒一次，
// 行操作（配对/连接/断开/取消配对）同一时间只允许一个。
type BluetoothPanel struct {
	repaint          func()
	action           func()
	actionBack       bool
	headerTransition ui.ElementTransition

	mu       sync.Mutex
	enabled  bool
	present  bool
	known    bool
	devices  []bluetooth.Device
	nearby   []bluetooth.Device
	loading  bool
	scanning bool
	scanned  bool
	busyAddr uint64
	busyOp   string
	err      string
	stopped  bool
}

// NewBluetoothPanel 创建蓝牙面板。action 非空时显示右上角动作按钮。
func NewBluetoothPanel(repaint func(), action func(), actionBack bool) *BluetoothPanel {
	return &BluetoothPanel{repaint: repaint, action: action, actionBack: actionBack}
}

// SetHeaderTransition 设置详情页头部的共享过渡动画。
func (p *BluetoothPanel) SetHeaderTransition(tr ui.ElementTransition) {
	p.headerTransition = tr
}

// Stop 停止面板后续刷新。
func (p *BluetoothPanel) Stop() {
	p.mu.Lock()
	p.stopped = true
	p.mu.Unlock()
}

// Build 绘制面板。首次绘制时查询一次状态，就绪后自动扫描附近设备。
func (p *BluetoothPanel) Build(c *ui.Context) {
	t := c.Theme()

	p.mu.Lock()
	enabled, present, known, loading := p.enabled, p.present, p.known, p.loading
	scanning, scanned := p.scanning, p.scanned
	busyAddr, busyOp := p.busyAddr, p.busyOp
	errText := p.err
	devices := slices.Clone(p.devices)
	nearby := slices.Clone(p.nearby)
	p.mu.Unlock()

	if !known && !loading {
		p.refresh()
	}
	if known && enabled && present && !scanned && !scanning {
		p.scan()
	}

	panelRoot(c, func() {
		p.header(c, enabled, present, known, devices)

		if errText != "" {
			secondaryText(c, errText, 11)
		}

		switch {
		case !known:
			secondaryText(c, "正在读取蓝牙状态…", 12)
			return
		case !present:
			secondaryText(c, "未检测到蓝牙适配器", 12)
			return
		case !enabled:
			secondaryText(c, "蓝牙已关闭", 12)
			return
		}

		// 列表头：已配对分组标题与扫描入口，布局对齐 WiFi 的“可用网络/刷新”行。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			secondaryText(c, "已配对的设备", 11)
			ui.Spacer(c)
			switch {
			case scanning:
				secondaryText(c, "正在扫描…", 11)
			case busyOp != "":
				rowActionButton(c, "刷新", true, nil)
			default:
				actionButton(c, "刷新", func() { p.scan() })
			}
		})

		ui.Scroll(c).FillWidth().MaxHeight(250).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				if len(devices) == 0 {
					secondaryText(c, "暂无已配对设备", 12)
				}
				for _, device := range devices {
					p.deviceRow(c, device, busyAddr, busyOp)
				}

				ui.Divider(c).TextColor(t.Border)
				secondaryText(c, "附近设备", 11)
				switch {
				case len(nearby) == 0 && scanning:
					secondaryText(c, "正在扫描附近设备…", 12)
				case len(nearby) == 0:
					secondaryText(c, "未发现附近设备，可点击刷新", 12)
				default:
					for _, device := range nearby {
						p.nearbyRow(c, device, busyAddr, busyOp)
					}
				}
			})
		})
	})
}

func (p *BluetoothPanel) header(c *ui.Context, enabled, present, known bool, devices []bluetooth.Device) {
	t := c.Theme()
	title, subtitle := bluetoothHeaderText(devices, enabled, present, known)

	border := ui.RGBA(255, 255, 255, 0.45)
	if !enabled {
		if t.Dark {
			border = ui.RGBA(255, 255, 255, 0.14)
		} else {
			border = ui.RGBA(0, 0, 0, 0.10)
		}
	}

	header := ui.Box(c).FillWidth().Height(56).Radius(14).BorderWidth(1).BorderColor(border)
	if p.headerTransition.Match != nil || p.headerTransition.Enter != nil || p.headerTransition.Exit != nil || p.headerTransition.Duration != 0 || p.headerTransition.Animation != nil || p.headerTransition.Fly || p.headerTransition.Size || p.headerTransition.Colors || p.headerTransition.Shadows || p.headerTransition.Height {
		header.Transition(p.headerTransition)
	}
	if enabled {
		header.Gradient(t.Accent.Alpha(0.58), t.Accent.Alpha(0.32), 180)
	} else if t.Dark {
		header.Background(ui.RGBA(255, 255, 255, 0.07))
	} else {
		header.Background(ui.RGBA(0, 0, 0, 0.04))
	}

	header.Children(func() {
		// 与快捷设置里的蓝牙 tile 使用同一套内容位置：左侧 12、图标 22、
		// 间距 10。展开时只让蓝色背景向右撑满，图标和文字不移动。
		toggle := ui.ButtonBase(c).Fill().Radius(14).Justify(ui.Start).
			Padding(10, p.headerRightPadding(), 10, 12)
		if toggle.Hovered() {
			if enabled {
				toggle.Background(ui.RGBA(255, 255, 255, 0.10))
			} else if t.Dark {
				toggle.Background(ui.RGBA(255, 255, 255, 0.08))
			} else {
				toggle.Background(ui.RGBA(0, 0, 0, 0.05))
			}
		}
		toggle.Children(func() {
			ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Image(c, iconBluetooth).Size(22, 22).TextColor(t.Text)
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(t.Text).SingleLine().Ellipsis("…")
					sub := ui.Text(c, subtitle).FontSize(11).TextColor(t.Text).SingleLine().Ellipsis("…")
					if enabled {
						sub.Opacity(0.78)
					} else {
						sub.Opacity(0.6)
					}
				})
			})
		})
		if toggle.Clicked() && known && present {
			p.toggle(!enabled)
		}

		if p.action != nil {
			actionIcon := iconChevronRight
			tooltip := "蓝牙设置"
			if p.actionBack {
				actionIcon = iconChevronLeft
				tooltip = "返回"
			}
			action := ui.ButtonBase(c).Size(28, 28).Radius(8).Justify(ui.Center).
				Attach(ui.AnchorRight, ui.AnchorRight).Right(8).Tooltip(tooltip)
			if action.Hovered() {
				if enabled {
					action.Background(ui.RGBA(255, 255, 255, 0.22))
				} else if t.Dark {
					action.Background(ui.RGBA(255, 255, 255, 0.12))
				} else {
					action.Background(ui.RGBA(0, 0, 0, 0.08))
				}
			}
			action.Children(func() { ui.Image(c, actionIcon).Size(15, 15).TextColor(t.Text) })
			if action.Clicked() {
				p.action()
			}
		}
	})
}

func (p *BluetoothPanel) headerRightPadding() float32 {
	if p.action != nil {
		return 44
	}
	return 12
}

// bluetoothHeaderText 根据状态与已连接设备生成头部标题/副标题。
// devices 由调用方在持锁时克隆传入，避免读取共享切片。
func bluetoothHeaderText(devices []bluetooth.Device, enabled, present, known bool) (string, string) {
	switch {
	case !known:
		return "蓝牙", "正在读取"
	case !present:
		return "蓝牙", "未检测到"
	case !enabled:
		return "蓝牙", "已关闭"
	}
	for _, d := range devices {
		if d.Connected {
			return d.Name, "已连接"
		}
	}
	return "蓝牙", "已开启"
}

// deviceRow 是已配对设备行：整行不可点击，操作集中在行内按钮——
// 连接/断开（文字按钮）与取消配对（✕ 图标按钮），忙时全部禁用。
func (p *BluetoothPanel) deviceRow(c *ui.Context, device bluetooth.Device, busyAddr uint64, busyOp string) {
	t := c.Theme()
	status := "已配对"
	if device.Connected {
		status = "已连接"
	}
	label := "连接"
	if device.Connected {
		label = "断开"
	}
	switch {
	case busyAddr == device.Address && busyOp == "connect":
		status, label = "正在连接…", "连接中…"
	case busyAddr == device.Address && busyOp == "disconnect":
		status, label = "正在断开…", "断开中…"
	case busyAddr == device.Address && busyOp == "unpair":
		status = "正在取消配对…"
	}
	disabled := busyOp != ""

	row := ui.Box(c.Key(fmt.Sprintf("bt-paired-%x", device.Address))).
		FillWidth().Height(44).Radius(10)
	if t.Dark {
		row.Background(ui.RGBA(255, 255, 255, 0.05))
	} else {
		row.Background(ui.RGBA(0, 0, 0, 0.03))
	}
	row.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Padding(0, 10).Children(func() {
			ui.Image(c, iconBluetooth).Size(17, 17)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, device.Name).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("…")
				secondaryText(c, status, 10)
			})
			rowActionButton(c, label, disabled, func() {
				if device.Connected {
					p.disconnect(device.Address)
				} else {
					p.connect(device.Address)
				}
			})
			rowIconButton(c, iconClose, "取消配对", disabled, func() {
				p.unpair(device.Address)
			})
		})
	})
}

// nearbyRow 是附近未配对设备行：名称（或地址）+ 状态 + 配对按钮。
func (p *BluetoothPanel) nearbyRow(c *ui.Context, device bluetooth.Device, busyAddr uint64, busyOp string) {
	t := c.Theme()
	status := "未配对"
	label := "配对"
	if busyAddr == device.Address && busyOp == "pair" {
		status, label = "正在配对…", "配对中…"
	}
	disabled := busyOp != ""

	row := ui.Box(c.Key(fmt.Sprintf("bt-near-%x", device.Address))).
		FillWidth().Height(44).Radius(10)
	if t.Dark {
		row.Background(ui.RGBA(255, 255, 255, 0.05))
	} else {
		row.Background(ui.RGBA(0, 0, 0, 0.03))
	}
	row.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(8).Padding(0, 10).Children(func() {
			ui.Image(c, iconBluetooth).Size(17, 17)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, device.Name).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("…")
				secondaryText(c, status, 10)
			})
			rowActionButton(c, label, disabled, func() { p.pair(device.Address) })
		})
	})
}

// rowActionButton 是设备行的行内文字按钮；disabled 时降透明度并忽略点击。
func rowActionButton(c *ui.Context, label string, disabled bool, onClick func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Padding(8, 10).Radius(8).Height(28).Shrink(0)
	if disabled {
		b.Opacity(0.5)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.Text)
	})
	if b.Clicked() && !disabled && onClick != nil {
		onClick()
	}
}

// rowIconButton 是设备行的行内图标按钮，语义同 rowActionButton。
func rowIconButton(c *ui.Context, icon *ui.SVG, tip string, disabled bool, onClick func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Size(26, 26).Radius(6).Justify(ui.Center).Tooltip(tip)
	if disabled {
		b.Opacity(0.5)
	} else if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Image(c, icon).Size(13, 13).TextColor(t.Text).Opacity(0.7)
	})
	if b.Clicked() && !disabled && onClick != nil {
		onClick()
	}
}

// beginOp 占用操作槽：已有操作进行中或面板已停止时返回 false。
// 成功时清空上次错误并立即重绘，让按钮进入忙态。
func (p *BluetoothPanel) beginOp(addr uint64, op string) bool {
	p.mu.Lock()
	if p.stopped || p.busyOp != "" {
		p.mu.Unlock()
		return false
	}
	p.busyAddr, p.busyOp = addr, op
	p.err = ""
	p.mu.Unlock()
	p.repaint()
	return true
}

// endOp 释放操作槽并记录错误；面板已停止时不重绘。
// 只在成功后调用 refresh：refresh 成功会清空错误，失败路径必须保留错误文案。
func (p *BluetoothPanel) endOp(err error) {
	p.mu.Lock()
	if err != nil {
		p.err = err.Error()
	}
	p.busyAddr, p.busyOp = 0, ""
	stopped := p.stopped
	p.mu.Unlock()
	if !stopped {
		p.repaint()
	}
}

func (p *BluetoothPanel) connect(addr uint64) {
	if !p.beginOp(addr, "connect") {
		return
	}
	go func() {
		err := bluetooth.Connect(addr)
		p.endOp(err)
		if err == nil {
			p.refresh()
		}
	}()
}

func (p *BluetoothPanel) disconnect(addr uint64) {
	if !p.beginOp(addr, "disconnect") {
		return
	}
	go func() {
		err := bluetooth.Disconnect(addr)
		p.endOp(err)
		if err == nil {
			p.refresh()
		}
	}()
}

func (p *BluetoothPanel) pair(addr uint64) {
	if !p.beginOp(addr, "pair") {
		return
	}
	go func() {
		// Pair 会弹系统配对对话框并阻塞至用户完成/取消。
		err := bluetooth.Pair(addr)
		if err == nil {
			// 配对成功的设备进入已配对列表，从附近列表移除避免重复。
			p.mu.Lock()
			p.nearby = slices.DeleteFunc(p.nearby, func(d bluetooth.Device) bool {
				return d.Address == addr
			})
			p.mu.Unlock()
		}
		p.endOp(err)
		if err == nil {
			p.refresh()
		}
	}()
}

func (p *BluetoothPanel) unpair(addr uint64) {
	if !p.beginOp(addr, "unpair") {
		return
	}
	go func() {
		err := bluetooth.Unpair(addr)
		p.endOp(err)
		if err == nil {
			p.refresh()
		}
	}()
}

// scan 扫描附近可发现设备（约 5 秒）。已在扫描、面板不可用时直接返回。
func (p *BluetoothPanel) scan() {
	p.mu.Lock()
	if p.stopped || p.scanning || !p.enabled || !p.present || !p.known {
		p.mu.Unlock()
		return
	}
	p.scanning = true
	p.err = ""
	p.mu.Unlock()
	p.repaint()

	go func() {
		devices, err := bluetooth.Scan()
		p.mu.Lock()
		p.scanning = false
		p.scanned = true
		if err != nil {
			p.err = err.Error()
		} else {
			// 剔除已配对设备，避免与上方列表重复。
			p.nearby = slices.DeleteFunc(devices, func(d bluetooth.Device) bool {
				return d.Paired || d.Remembered || d.Connected
			})
		}
		stopped := p.stopped
		p.mu.Unlock()
		if !stopped {
			p.repaint()
		}
	}()
}

func (p *BluetoothPanel) toggle(enable bool) {
	p.mu.Lock()
	p.enabled = enable
	p.err = ""
	p.mu.Unlock()
	p.repaint()

	go func() {
		err := bluetooth.SetEnabled(enable)
		time.Sleep(time.Second)
		if err != nil {
			// 设置失败回滚乐观更新，保留错误文案（refresh 成功会清空错误）。
			p.mu.Lock()
			p.enabled = !enable
			p.err = err.Error()
			p.mu.Unlock()
			p.repaint()
			return
		}
		p.refresh()
		if enable {
			p.scan()
		}
	}()
}

func (p *BluetoothPanel) refresh() {
	if !p.beginLoad() {
		return
	}
	go func() {
		enabled, present, err := bluetooth.State()
		var devices []bluetooth.Device
		if err == nil && present && enabled {
			devices, err = bluetooth.Devices()
		}
		p.mu.Lock()
		p.loading = false
		p.known = true
		if err != nil {
			p.err = err.Error()
		} else {
			p.enabled, p.present = enabled, present
			p.devices = devices
			p.err = ""
		}
		stopped := p.stopped
		p.mu.Unlock()
		if !stopped {
			p.repaint()
		}
	}()
}

func (p *BluetoothPanel) beginLoad() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped || p.loading {
		return false
	}
	p.loading = true
	return true
}
