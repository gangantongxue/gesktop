package desktopui

import (
	"sync"
	"time"

	"gesktop/internal/bluetooth"
	"gesktop/internal/system"

	"github.com/egoist/mygo/ui"
)

// BluetoothPanel 显示蓝牙开关和已配对设备。只在面板打开/切换开关时查询，
// 不做附近设备扫描。
type BluetoothPanel struct {
	repaint          func()
	action           func()
	actionBack       bool
	headerTransition ui.ElementTransition

	mu      sync.Mutex
	enabled bool
	present bool
	known   bool
	devices []bluetooth.Device
	loading bool
	err     string
	stopped bool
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

// Build 绘制面板。第一次绘制时查询一次状态和设备。
func (p *BluetoothPanel) Build(c *ui.Context) {
	p.mu.Lock()
	enabled, present, known, loading := p.enabled, p.present, p.known, p.loading
	devices := append([]bluetooth.Device(nil), p.devices...)
	errText := p.err
	p.mu.Unlock()

	if !known && !loading {
		p.refresh()
	}

	panelRoot(c, func() {
		p.header(c, enabled, present, known)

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

		secondaryText(c, "已配对的设备", 11)
		if len(devices) == 0 {
			secondaryText(c, "暂无已配对设备", 12)
		}
		ui.Scroll(c).FillWidth().MaxHeight(250).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, device := range devices {
					p.deviceRow(c, device)
				}
			})
		})
	})
}

func (p *BluetoothPanel) header(c *ui.Context, enabled, present, known bool) {
	t := c.Theme()
	title, subtitle := bluetoothHeaderText(p, enabled, present, known)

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

func bluetoothHeaderText(p *BluetoothPanel, enabled, present, known bool) (string, string) {
	switch {
	case !known:
		return "蓝牙", "正在读取"
	case !present:
		return "蓝牙", "未检测到"
	case !enabled:
		return "蓝牙", "已关闭"
	}
	for _, d := range p.devices {
		if d.Connected {
			return d.Name, "已连接"
		}
	}
	return "蓝牙", "已开启"
}

func (p *BluetoothPanel) deviceRow(c *ui.Context, device bluetooth.Device) {
	t := c.Theme()
	b := ui.ButtonBase(c).FillWidth().Height(44).Padding(6, 8).Radius(10).Justify(ui.Start)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Image(c, iconBluetooth).Size(17, 17)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, device.Name).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("…")
				status := "已配对"
				if device.Connected {
					status = "已连接"
				}
				secondaryText(c, status, 10)
			})
			secondaryText(c, "管理", 10)
		})
	})
	if b.Clicked() {
		_ = system.OpenSettings("bluetooth")
	}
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
		p.mu.Lock()
		if err != nil {
			p.err = err.Error()
		}
		p.mu.Unlock()
		p.refresh()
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
