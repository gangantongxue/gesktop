package desktopui

import (
	"sync"
	"time"

	"gesktop/internal/netinfo"
	"gesktop/internal/sysinfo"
	"gesktop/internal/system"

	"github.com/egoist/mygo/ui"
)

// WiFiPanel 是 WiFi 列表/连接面板。扫描只在面板打开或用户刷新时执行；
// 面板关闭后不再发起任何任务。
type WiFiPanel struct {
	snapshot func() sysinfo.Snapshot
	repaint  func()
	back     func()

	mu       sync.Mutex
	networks []netinfo.Network
	loading  bool
	err      string
	selected string
	password string
	busy     string
	enabled  bool
	toggling bool
	started  bool
	scanned  bool
	stopped  bool
}

// NewWiFiPanel 创建 WiFi 面板。back 非空时显示返回按钮。
func NewWiFiPanel(snapshot func() sysinfo.Snapshot, repaint func(), back func()) *WiFiPanel {
	return &WiFiPanel{snapshot: snapshot, repaint: repaint, back: back}
}

// Stop 停止面板后续的刷新，不等待正在进行的扫描。
func (p *WiFiPanel) Stop() {
	p.mu.Lock()
	p.stopped = true
	p.mu.Unlock()
}

// Build 绘制面板。第一次绘制时触发一次扫描。
func (p *WiFiPanel) Build(c *ui.Context) {
	snap := p.snapshot()
	p.mu.Lock()
	if !p.started {
		p.started = true
		p.enabled = snap.WiFiEnabled
	}
	if !p.toggling {
		p.enabled = snap.WiFiEnabled
	}
	enabled := p.enabled
	loading, errText, selected, busy := p.loading, p.err, p.selected, p.busy
	networks := append([]netinfo.Network(nil), p.networks...)
	p.mu.Unlock()

	if enabled && !p.hasScanned() {
		p.scan(false)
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
			ui.Text(c, "WiFi").FontSize(14).FontWeight(600).TextColor(t.Text)
			ui.Spacer(c)
			on := enabled
			sw := ui.Switch(c, &on)
			if sw.Changed() {
				p.toggle(on)
			}
		})

		if !enabled {
			secondaryText(c, "WiFi 已关闭", 12)
			return
		}

		if snap.WiFiSSID != "" {
			ui.Box(c).FillWidth().Radius(10).Padding(10).Background(t.Surface).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
					ui.Image(c, wifiIcon(snap.WiFiSignal)).Size(20, 20)
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						ui.Text(c, snap.WiFiSSID).FontSize(13).FontWeight(500).SingleLine().Ellipsis("…")
						secondaryText(c, "已连接", 11)
					})
					actionButton(c, "断开", p.disconnect)
				})
			})
		}

		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			secondaryText(c, "可用网络", 11)
			ui.Spacer(c)
			if loading {
				secondaryText(c, "正在扫描…", 11)
			} else {
				actionButton(c, "刷新", func() { p.scan(true) })
			}
		})

		if errText != "" {
			secondaryText(c, errText, 11)
		}

		if len(networks) == 0 && !loading {
			secondaryText(c, "未发现 WiFi 网络", 12)
		}

		ui.Scroll(c).FillWidth().MaxHeight(220).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				for _, network := range networks {
					p.networkRow(c, network, busy)
				}
			})
		})

		if selected != "" {
			p.passwordRow(c, selected)
		}

		ui.Divider(c).TextColor(t.Border)
		actionButton(c, "设置", func() { _ = system.OpenSettings("wifi") })
	})
}

func (p *WiFiPanel) hasScanned() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.scanned || p.loading
}

func (p *WiFiPanel) networkRow(c *ui.Context, network netinfo.Network, busy string) {
	t := c.Theme()
	b := ui.ButtonBase(c).FillWidth().Height(44).Padding(6, 8).Radius(8).Justify(ui.Start)
	if b.Hovered() {
		b.Background(t.SurfaceHover)
	}
	b.Children(func() {
		ui.Row(c).Fill().AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Image(c, wifiIcon(network.Signal)).Size(17, 17)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, network.SSID).FontSize(12).TextColor(t.Text).SingleLine().Ellipsis("…")
				secondaryText(c, networkSubtitle(network, busy == network.SSID), 10)
			})
			if network.Connected {
				secondaryText(c, "已连接", 10)
			} else if network.Secure {
				text := "加密"
				if network.Enterprise() {
					text = "企业"
				}
				secondaryText(c, text, 10)
			}
		})
	})
	if b.Clicked() {
		p.choose(network)
	}
}

func networkSubtitle(network netinfo.Network, busy bool) string {
	if busy {
		return "正在连接…"
	}
	switch {
	case network.Connected:
		return "已连接"
	case network.Enterprise():
		return "企业网络，请在设置中连接"
	case network.ProfileKnown:
		return "已保存"
	case network.Secure:
		return "需要密码"
	default:
		return "开放网络"
	}
}

func (p *WiFiPanel) passwordRow(c *ui.Context, ssid string) {
	t := c.Theme()
	ui.Box(c).FillWidth().Radius(10).Padding(10).Background(t.Surface).Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, ssid).FontSize(12).FontWeight(500).TextColor(t.Text).SingleLine().Ellipsis("…")
			ui.TextInput(c, &p.password).Password().FillWidth().Height(30).Placeholder("密码")
			ui.Row(c).Gap(6).Children(func() {
				actionButton(c, "连接", func() {
					p.connect(ssid, p.password)
				})
				actionButton(c, "取消", func() {
					p.mu.Lock()
					p.selected = ""
					p.password = ""
					p.mu.Unlock()
					p.repaint()
				})
			})
		})
	})
}

func (p *WiFiPanel) choose(network netinfo.Network) {
	if network.Connected {
		return
	}
	if network.Enterprise() {
		p.setErr("企业网络请在设置中连接")
		return
	}
	if network.ProfileKnown || !network.Secure {
		p.connect(network.SSID, "")
		return
	}
	p.mu.Lock()
	p.selected = network.SSID
	p.password = ""
	p.err = ""
	p.mu.Unlock()
	p.repaint()
}

func (p *WiFiPanel) connect(ssid, password string) {
	p.mu.Lock()
	if p.busy != "" {
		p.mu.Unlock()
		return
	}
	p.busy = ssid
	p.err = ""
	p.selected = ""
	p.password = ""
	p.mu.Unlock()
	p.repaint()

	go func() {
		err := netinfo.ConnectWiFi(ssid, password)
		p.mu.Lock()
		p.busy = ""
		if err != nil {
			p.err = err.Error()
		}
		p.mu.Unlock()
		if err == nil {
			p.scan(true)
		} else {
			p.repaint()
		}
	}()
}

func (p *WiFiPanel) disconnect() {
	go func() {
		if err := netinfo.DisconnectWiFi(); err != nil {
			p.setErr(err.Error())
			return
		}
		p.scan(true)
	}()
}

func (p *WiFiPanel) toggle(enable bool) {
	p.mu.Lock()
	p.enabled = enable
	p.toggling = true
	p.err = ""
	p.mu.Unlock()
	p.repaint()

	go func() {
		err := netinfo.SetWiFiEnabled(enable)
		time.Sleep(time.Second)
		p.mu.Lock()
		p.toggling = false
		if err != nil {
			p.err = err.Error()
		}
		p.mu.Unlock()
		if err == nil && enable {
			p.scan(true)
		} else {
			p.repaint()
		}
	}()
}

func (p *WiFiPanel) scan(force bool) {
	p.mu.Lock()
	if p.stopped || p.loading || !p.enabled {
		p.mu.Unlock()
		return
	}
	p.loading = true
	p.err = ""
	p.mu.Unlock()
	p.repaint()

	go func() {
		var (
			networks []netinfo.Network
			err      error
		)
		if force {
			networks, err = netinfo.ScanWiFiFresh()
		} else {
			networks, err = netinfo.ScanWiFi()
		}
		p.mu.Lock()
		p.loading = false
		p.scanned = true
		if err != nil {
			p.err = err.Error()
		} else {
			p.networks = networks
		}
		stopped := p.stopped
		p.mu.Unlock()
		if !stopped {
			p.repaint()
		}
	}()
}

func (p *WiFiPanel) setErr(text string) {
	p.mu.Lock()
	p.err = text
	p.mu.Unlock()
	p.repaint()
}
