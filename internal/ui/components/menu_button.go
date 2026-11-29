package components

import "github.com/egoist/mygo/ui"

// menuLookKey 用按钮自身保存跨帧的菜单外观状态。
type menuLookKey struct{}

// menuLookState 记录菜单开合与指针是否曾进入、离开面板。
// Root 每帧重建，状态必须挂在按钮元素上，否则移出判断会被重置。
type menuLookState struct {
	Open          bool
	PointerInside bool
	PointerLeft   bool
}

// GlassIconButton 创建玻璃表面上的图标按钮：透明底、悬停浅高亮、
// 固定内边距与圆角。后续工具栏图标按钮可直接复用这套外观。
func GlassIconButton(c *ui.Context, icon *ui.SVG, size float32, label, tooltip string, align ui.Align) ui.Element {
	b := ui.ButtonBase(c).Label(label).Tooltip(tooltip).Padding(2).Radius(6).AlignSelf(align)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	if icon != nil {
		b.Children(func() { ui.Image(c, icon).Size(size, size) })
	}
	return b
}

// GlassMenuButton 给按钮挂上玻璃材质的自绘菜单，并覆盖主题默认的蓝色高亮：
// 有效高亮改为中性浅色；指针移出面板后清除视觉预选，但菜单保持展开。
// 关闭仍由 mygo 原来的“再次点击按钮”或“点击外部”规则决定。
func GlassMenuButton(c *ui.Context, trigger ui.Element, spec Spec, build func(*ui.Menu), style ...func(ui.Element)) {
	st := ui.Local(trigger, menuLookKey{}, func() menuLookState { return menuLookState{} })
	if st == nil {
		return
	}
	// Open 由 mygo 回写；为 false 表示本次才打开或已关闭，清掉上次的离开标记。
	if !st.Open {
		st.PointerInside, st.PointerLeft = false, false
	}

	t := c.Theme()
	itemStyle := func(item ui.Element) {
		switch {
		case item.IsDisabled():
			// 禁用项保留主题的 muted 文字色，只去掉可能残留的背景。
			item.Background(ui.Transparent)
		case item.Highlighted() && !st.PointerLeft:
			item.Background(t.SurfaceHover).TextColor(t.Text)
		default:
			item.Background(ui.Transparent).TextColor(t.Text)
		}
		if len(style) > 0 && style[0] != nil {
			style[0](item)
		}
	}

	opts := GlassMenuOptions(spec, itemStyle)
	opts.Open = &st.Open
	panel := opts.Panel
	opts.Panel = func(p ui.Element) {
		if panel != nil {
			panel(p)
		}
		inside := p.Hovered()
		if st.PointerInside && !inside {
			st.PointerLeft = true
		}
		if inside {
			st.PointerLeft = false
		}
		st.PointerInside = inside
	}
	trigger.PopoverMenuButton(build, opts)
}
