package desktopui

import (
	"sync"
	"time"

	"gesktop/internal/netinfo"
	"gesktop/internal/sysinfo"

	"github.com/egoist/mygo/ui"
)

const (
	wifiRowHeight      = float32(44)
	wifiRowPadX        = float32(8)
	wifiIconSize       = float32(17)
	wifiRowGap         = float32(10)
	wifiTitleSize      = float32(12)
	wifiSubtitleSize   = float32(10)
	wifiFieldHeight    = float32(34)
	wifiFieldBorderTop = float32(8)
	wifiFieldRadius    = float32(8)
	wifiFieldRootTop   = (wifiRowHeight - wifiFieldHeight) / 2
	wifiTextX          = wifiRowPadX + wifiIconSize + wifiRowGap
	wifiLabelInset     = float32(12)
	wifiLabelSize      = float32(10)
	wifiLabelMaxWidth  = float32(180)
)

// clamp01 把动画进度限制在 0..1。
func clamp01(v float32) float32 { return max(0, min(1, v)) }

// smoothstep01 提供两端速度为 0 的缓动，避免边框/标签突然出现。
func smoothstep01(v float32) float32 {
	v = clamp01(v)
	return v * v * (3 - 2*v)
}

func lerp32(a, b, t float32) float32 { return a + (b-a)*t }

func actionProgress(progress float32) float32 {
	return smoothstep01((progress - 0.18) / 0.82)
}

// WiFiPanel 是 WiFi 列表/连接面板。扫描只在面板打开或用户刷新时执行；
// 面板关闭后不再发起任何任务。
type WiFiPanel struct {
	snapshot func() sysinfo.Snapshot
	repaint  func()
	// action 非空时显示右侧动作按钮：back=true 为返回，false 为进入系统设置。
	action     func()
	actionBack bool
	// headerTransition 用于快捷设置页与详情页之间的共享头部过渡。
	headerTransition ui.ElementTransition

	mu             sync.Mutex
	networks       []netinfo.Network
	loading        bool
	err            string
	selected       string
	password       string
	passwordReveal bool
	busy           string
	enabled        bool
	toggling       bool
	started        bool
	scanned        bool
	stopped        bool

	animSeed string
}

// NewWiFiPanel 创建 WiFi 面板。action 非空时显示右上角动作按钮。
func NewWiFiPanel(snapshot func() sysinfo.Snapshot, repaint func(), action func(), actionBack bool) *WiFiPanel {
	return &WiFiPanel{snapshot: snapshot, repaint: repaint, action: action, actionBack: actionBack}
}

// SetHeaderTransition 设置详情页头部的共享过渡动画。
func (p *WiFiPanel) SetHeaderTransition(tr ui.ElementTransition) {
	p.headerTransition = tr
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

	panelRoot(c, func() {
		p.header(c, snap, enabled)

		if !enabled {
			secondaryText(c, "WiFi 已关闭", 12)
			return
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

		visible := make([]netinfo.Network, 0, len(networks))
		for _, n := range networks {
			if !n.Connected {
				visible = append(visible, n)
			}
		}
		if len(visible) == 0 && !loading {
			secondaryText(c, "未发现其他 WiFi 网络", 12)
		}

		ui.Scroll(c).FillWidth().MaxHeight(250).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, network := range visible {
					p.networkRow(c, network, busy, selected)
				}
			})
		})
	})
}

func (p *WiFiPanel) hasScanned() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.scanned || p.loading
}

func (p *WiFiPanel) header(c *ui.Context, snap sysinfo.Snapshot, enabled bool) {
	t := c.Theme()
	title, subtitle := wifiHeaderText(snap, enabled)
	icon := iconWiFiOff
	if enabled {
		icon = iconWiFi4
		if snap.WiFiSSID != "" {
			icon = wifiIcon(snap.WiFiSignal)
		}
	}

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
		// 与快捷设置里的 WiFi tile 使用同一套内容位置：左侧 12、图标 22、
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
				ui.Image(c, icon).Size(22, 22).TextColor(t.Text)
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
		if toggle.Clicked() {
			p.toggle(!enabled)
		}

		if p.action != nil {
			actionIcon := iconChevronRight
			tooltip := "网络设置"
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
			action.Children(func() {
				ui.Image(c, actionIcon).Size(15, 15).TextColor(t.Text)
			})
			if action.Clicked() {
				p.action()
			}
		}
	})
}

func (p *WiFiPanel) headerRightPadding() float32 {
	if p.action != nil {
		return 44
	}
	return 12
}

func wifiHeaderText(snap sysinfo.Snapshot, enabled bool) (string, string) {
	switch {
	case !enabled:
		return "WiFi", "已关闭"
	case snap.WiFiSSID != "":
		return snap.WiFiSSID, "已连接"
	default:
		return "WiFi", "未连接"
	}
}

func (p *WiFiPanel) networkRow(c *ui.Context, network netinfo.Network, busy, selected string) {
	t := c.Theme()
	expanded := selected == network.SSID

	target := float32(0)
	if expanded {
		target = 1
	}
	row := ui.Box(c.Key("wifi-row-" + network.SSID)).FillWidth().Height(wifiRowHeight)

	p.mu.Lock()
	seed := p.animSeed == network.SSID
	if seed {
		p.animSeed = ""
	}
	p.mu.Unlock()
	if seed {
		row.Jump("expand", 0)
	}
	progress := clamp01(row.AnimateTo("expand", target, ui.Animation{
		Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0},
	}))

	// 需要密码且未保存的网络才把名称浮到输入框上边框；开放/已保存网络
	// 保持原来的名称样式，只在右侧出现 X/✓。
	floating := network.Secure && !network.ProfileKnown
	labelProgress := float32(0)
	if floating {
		labelProgress = progress
	}

	subtitle := networkSubtitle(network, busy == network.SSID)
	_, titleH := c.MeasureText(0, ui.Span{Text: network.SSID, Size: wifiTitleSize})
	_, subtitleH := c.MeasureText(0, ui.Span{Text: subtitle, Size: wifiSubtitleSize})
	// 普通行的标题/副标题列垂直居中；标签从这里开始移动，避免首帧跳位。
	titleY := (wifiRowHeight - (titleH + 1 + subtitleH)) / 2

	labelSize := lerp32(wifiTitleSize, wifiLabelSize, labelProgress)
	labelW, _ := c.MeasureText(0, ui.Span{Text: network.SSID, Size: labelSize})
	labelW = min(labelW, wifiLabelMaxWidth)
	// 横向先走完，标签离开左上圆角后再压到框线上，避免文字擦到圆角。
	labelSlide := smoothstep01(min(labelProgress/0.3, 1))
	labelX := wifiTextX + wifiLabelInset*labelSlide
	labelY := lerp32(titleY, wifiFieldRootTop, labelProgress)
	labelColor := t.Text.Mix(t.Accent, labelProgress)

	row.Children(func() {
		// 普通态整行按钮放在最底层：悬停底色在文字/图标下面，不会盖住字样。
		// 内容层全部 PassThrough，点击仍会落到这层按钮上。
		if !expanded && progress < 0.05 {
			// 负 ZIndex 让悬停底色排在图标和文字下面；内容层 PassThrough，
			// 所以按钮仍然能收到整行的悬停与点击。
			normal := ui.ButtonBase(c).Label(network.SSID).Absolute().Left(0).Right(0).Top(0).
				Height(wifiRowHeight).Radius(10).Justify(ui.Start).ZIndex(-1)
			if normal.Hovered() {
				normal.Background(t.SurfaceHover)
			}
			if normal.Clicked() {
				p.choose(network)
			}
		}

		// 副标题/角标先画，随后输入框背景会自然盖住它们；不参与布局，
		// 也不需要用背景块去遮任何边框。
		if floating {
			if progress < 1 {
				secondaryText(c, subtitle, wifiSubtitleSize).
					Absolute().Left(wifiTextX).Top(titleY + titleH + 1).PassThrough().
					Opacity(0.62 * (1 - smoothstep01(min(progress/0.18, 1))))
			}
		} else {
			secondaryText(c, subtitle, wifiSubtitleSize).
				Absolute().Left(wifiTextX).Top(titleY + titleH + 1).PassThrough()
		}

		// 右侧“加密/企业”提示：展开时给 X/✓ 让位。
		if network.Secure {
			badge := "加密"
			if network.Enterprise() {
				badge = "企业"
			}
			secondaryText(c, badge, wifiSubtitleSize).
				Attach(ui.AnchorRight, ui.AnchorRight).Right(wifiRowPadX).PassThrough().
				Opacity(0.62 * (1 - smoothstep01(min(progress/0.18, 1))))
		}

		layout := ui.Row(c).FillWidth().Height(wifiRowHeight).AlignItems(ui.Center).
			Gap(wifiRowGap).Padding(0, wifiRowPadX).PassThrough()
		layout.Children(func() {
			ui.Image(c, wifiIcon(network.Signal)).Size(wifiIconSize, wifiIconSize).PassThrough()
			if floating && progress > 0 {
				p.passwordField(c, network, progress, labelX-wifiTextX, labelW)
			} else {
				ui.Spacer(c).PassThrough()
			}
			if progress > 0 {
				p.rowActionButtons(c, network, actionProgress(progress))
			}
		})

		// 名称始终是同一个文本节点：普通态就在行内位置，展开时平滑移到
		// 输入框左上并缩小、染成强调色，不再用两个文本互相淡入淡出。
		ui.Text(c, network.SSID).FontSize(labelSize).TextColor(labelColor).
			SingleLine().Ellipsis("…").MaxWidth(wifiLabelMaxWidth).
			Absolute().Left(labelX).Top(labelY).PassThrough()
	})
}

func networkSubtitle(network netinfo.Network, busy bool) string {
	if busy {
		return "正在连接…"
	}
	switch {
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

// passwordField 绘制行内密码输入态。高度仍由外层 44 的行决定，边框和输入
// 框都绝对定位在 34 高的槽内，绝不参与列表布局。
func (p *WiFiPanel) passwordField(c *ui.Context, network netinfo.Network, progress, labelX, labelW float32) {
	t := c.Theme()
	borderColor := t.Accent.Alpha(0.75)
	opacity := smoothstep01(min((progress-0.12)/0.5, 1))

	field := ui.Box(c).Grow(1).Height(wifiFieldHeight).Opacity(opacity)
	field.Children(func() {
		// 背景和输入内容只在这里画一次；后续边框是独立描边，不用背景块遮线。
		inputBox := ui.Box(c).Absolute().Left(0).Right(0).Top(wifiFieldBorderTop).Bottom(0).
			Radius(wifiFieldRadius).Background(t.Background.Alpha(0.18))
		inputBox.Children(func() {
			input := ui.TextInput(c, &p.password).Fill().
				Padding(0, 34, 0, 10). // top, right, bottom, left：右侧给眼睛按钮让位
				Placeholder("密码").Label(network.SSID + " 密码").
				Background(ui.Transparent).BorderWidth(0).BorderColor(ui.Transparent).Radius(0)
			if !p.passwordReveal {
				input.Password()
			}
			eye := iconEye
			eyeTip := "显示密码"
			if p.passwordReveal {
				eye = iconEyeOff
				eyeTip = "隐藏密码"
			}
			eyeBtn := ui.ButtonBase(c).Size(24, 24).Radius(6).Justify(ui.Center).
				Attach(ui.AnchorRight, ui.AnchorRight).Right(4).Tooltip(eyeTip)
			if eyeBtn.Hovered() {
				eyeBtn.Background(t.SurfaceHover)
			}
			eyeBtn.Children(func() { ui.Image(c, eye).Size(14, 14).TextColor(t.Text) })
			if eyeBtn.Clicked() {
				p.passwordReveal = !p.passwordReveal
				p.repaint()
			}
		})

		// 边框绘制在输入框上方，但必须 PassThrough：否则透明的边框盒会
		// 挡住下半部分输入框和眼睛按钮，造成“点击区域偏上”。
		ui.Box(c).Absolute().Left(0).Right(0).Top(wifiFieldBorderTop+wifiFieldRadius).Bottom(0).
			Radius(0, 0, wifiFieldRadius, wifiFieldRadius).
			BorderWidth(0, 1, 1, 1).BorderColor(borderColor).PassThrough()

		// 左上/右上圆角单独绘制，顶部缺口两侧仍保留完整圆角。
		ui.Box(c).Absolute().Left(0).Top(wifiFieldBorderTop).Size(wifiFieldRadius, wifiFieldRadius+1).
			Radius(wifiFieldRadius, 0, 0, 0).
			BorderWidth(1, 0, 0, 1).BorderColor(borderColor).PassThrough()
		ui.Box(c).Absolute().Right(0).Top(wifiFieldBorderTop).Size(wifiFieldRadius, wifiFieldRadius+1).
			Radius(0, wifiFieldRadius, 0, 0).
			BorderWidth(1, 1, 0, 0).BorderColor(borderColor).PassThrough()

		// 上边框用真实空档分段绘制：缺口里不画任何颜色，也不放遮罩块。
		gapStart := wifiFieldRadius
		gapEnd := max(labelX+labelW+4, gapStart)
		ui.Row(c).Absolute().Left(0).Right(0).Top(wifiFieldBorderTop).Height(2).PassThrough().Children(func() {
			ui.Box(c).Width(gapStart).Height(2).PassThrough()
			ui.Box(c).Width(max(gapEnd-gapStart, 0)).Height(2).PassThrough()
			ui.Box(c).Grow(1).Height(2).BorderWidth(1, 0, 0, 0).BorderColor(borderColor).PassThrough()
			ui.Box(c).Width(wifiFieldRadius).Height(2).PassThrough() // 右圆角也由圆角块绘制
		})
	})
}

func (p *WiFiPanel) rowActionButtons(c *ui.Context, network netinfo.Network, opacity float32) {
	opacity = clamp01(opacity)

	cancel := ui.ButtonBase(c).Size(30, 30).Radius(8).Justify(ui.Center).Tooltip("取消").
		Opacity(opacity)
	cancel.Background(ui.RGBA(220, 70, 70, 0.16))
	if cancel.Hovered() {
		cancel.Background(ui.RGBA(220, 70, 70, 0.28))
	}
	cancel.Children(func() { ui.Image(c, iconClose).Size(14, 14).TextColor(ui.RGB(220, 80, 80)) })
	if cancel.Clicked() && opacity > 0.15 {
		p.cancelSelection()
	}

	confirm := ui.ButtonBase(c).Size(30, 30).Radius(8).Justify(ui.Center).Tooltip("连接").
		Opacity(opacity)
	confirm.Background(ui.RGBA(60, 180, 110, 0.18))
	if confirm.Hovered() {
		confirm.Background(ui.RGBA(60, 180, 110, 0.30))
	}
	confirm.Children(func() { ui.Image(c, iconCheck).Size(14, 14).TextColor(ui.RGB(60, 170, 100)) })
	if confirm.Clicked() && opacity > 0.15 {
		p.confirmSelection(network)
	}
}

func (p *WiFiPanel) cancelSelection() {
	p.mu.Lock()
	p.selected = ""
	p.password = ""
	p.passwordReveal = false
	p.err = ""
	p.mu.Unlock()
	p.repaint()
}

func (p *WiFiPanel) confirmSelection(network netinfo.Network) {
	p.mu.Lock()
	password := p.password
	p.mu.Unlock()
	if network.Secure && !network.ProfileKnown {
		p.connect(network.SSID, password)
		return
	}
	p.connect(network.SSID, "")
}

func (p *WiFiPanel) choose(network netinfo.Network) {
	if network.Connected {
		return
	}
	if network.Enterprise() {
		p.setErr("企业网络请在设置中连接")
		return
	}
	p.mu.Lock()
	if p.selected == network.SSID {
		p.selected = ""
		p.password = ""
		p.passwordReveal = false
		p.mu.Unlock()
		p.repaint()
		return
	}
	p.selected = network.SSID
	p.password = ""
	p.passwordReveal = false
	p.err = ""
	p.animSeed = network.SSID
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
	p.passwordReveal = false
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
