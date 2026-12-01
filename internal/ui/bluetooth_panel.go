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
	repaint func()
	back    func()

	mu      sync.Mutex
	enabled bool
	present bool
	known   bool
	devices []bluetooth.Device
	loading bool
	err     string
	stopped bool
}

// NewBluetoothPanel 创建蓝牙面板。back 非空时显示返回按钮。
func NewBluetoothPanel(repaint func(), back func()) *BluetoothPanel {
	return &BluetoothPanel{repaint: repaint, back: back}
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

	t := c.Theme()
	ui.Column(c).Fill().Padding(14).Gap(10).Children(func() {
		ui.Row(c).FillWidth().Height(28).AlignItems(ui.Center).Gap(6).Children(func() {
			if p.back != nil {
				back := ui.ButtonBase(c).Size(24, 24).Radius(6).Justify(ui.Center).Tooltip("返回")
				if back.Hovered() {
					back.Background(t.SurfaceHover)
				}
				back.Children(func() { ui.Image(c, iconChevronLeft).Size(14, 14) })
				if back.Clicked() {
					p.back()
				}
			}
			ui.Text(c, "蓝牙").FontSize(14).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			on := enabled
			sw := ui.Switch(c, &on)
			if sw.Changed() {
				p.toggle(on)
			}
		})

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
		ui.Scroll(c).FillWidth().MaxHeight(220).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for _, device := range devices {
					p.deviceRow(c, device)
				}
			})
		})

		ui.Divider(c).TextColor(t.Border)
		actionButton(c, "设置", func() { _ = system.OpenSettings("bluetooth") })
	})
}

func (p *BluetoothPanel) deviceRow(c *ui.Context, device bluetooth.Device) {
	t := c.Theme()
	b := ui.ButtonBase(c).FillWidth().Height(42).Padding(6, 8).Radius(8).Justify(ui.Start)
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
