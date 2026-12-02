package desktopui

import (
	"gesktop/internal/notify"

	"github.com/egoist/mygo/ui"
)

// BuildToastCard 返回右上角通知卡片的内容构建函数：
// 手机风格单条通知，点击内容跳转源应用，X 手动关闭。
// 卡片自带圆角底色并铺满窗口，窗口底保持透明，随滑动层一起平移。
func BuildToastCard(item notify.Item, onLaunch, onClose func()) func(*ui.Context) {
	return func(c *ui.Context) {
		applyFont(c)
		t := c.Theme()
		c.Root().Background(ui.Transparent)

		var border ui.Color
		if t.Dark {
			border = ui.RGBA(255, 255, 255, 0.14)
		} else {
			border = ui.RGBA(0, 0, 0, 0.10)
		}
		card := ui.Box(c).Fill().Radius(12).BorderWidth(1).BorderColor(border)
		card.Background(t.Surface)
		card.Children(func() {
			ui.Column(c).Fill().Padding(12, 14).Children(func() {
				ui.Row(c).FillWidth().Gap(6).Children(func() {
					// 主体可点击跳转。
					body := ui.ButtonBase(c).Grow(1).Radius(8).Justify(ui.Start).Padding(4, 6)
					if body.Hovered() {
						if t.Dark {
							body.Background(ui.RGBA(255, 255, 255, 0.08))
						} else {
							body.Background(ui.RGBA(0, 0, 0, 0.05))
						}
					}
					body.Children(func() {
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
					if body.Clicked() && onLaunch != nil {
						onLaunch()
					}

					// 关闭按钮只收起当前卡片，不删除通知。
					close := ui.ButtonBase(c).Size(24, 24).Radius(6).Justify(ui.Center).
						Shrink(0).Tooltip("关闭")
					if close.Hovered() {
						if t.Dark {
							close.Background(ui.RGBA(255, 255, 255, 0.14))
						} else {
							close.Background(ui.RGBA(0, 0, 0, 0.08))
						}
					}
					close.Children(func() {
						ui.Image(c, iconClose).Size(12, 12).TextColor(t.Text).Opacity(0.7)
					})
					if close.Clicked() && onClose != nil {
						onClose()
					}
				})
			})
		})
	}
}
