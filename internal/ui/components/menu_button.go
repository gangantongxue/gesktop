package components

import "github.com/egoist/mygo/ui"

// menuLookKey 用按钮自身保存跨帧的菜单外观状态。
type menuLookKey struct{}

// genieStateKey 让吸入动画状态跟着触发按钮存活，而不是每帧重建。
type genieStateKey struct{}

// buttonAlignKey 记录按钮在容器里的对齐方式，菜单据此决定横向对齐。
type buttonAlignKey struct{}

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
	// 菜单不是按钮的子元素，无法从布局继承对齐，这里显式记下来。
	ui.Local(b, buttonAlignKey{}, func() ui.Align { return align })
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	if icon != nil {
		b.Children(func() {
			ui.Image(c, icon).Size(size, size).Label(label + "图标")
		})
	}
	return b
}

// GlassMenuButton 给按钮挂上默认配置的 Genie 菜单：向上吸入、260ms、
// 按钮边缘下 2 DIP。需要改方向或速度时用 GlassMenuButtonWith。
func GlassMenuButton(c *ui.Context, trigger ui.Element, spec Spec, build func(*ui.Menu), style ...func(ui.Element)) {
	GlassMenuButtonWith(c, trigger, GenieMenuConfig{
		Glass: spec,
		Genie: DefaultGenieSpec(),
		Build: build,
	}, style...)
}

// GlassMenuButtonWith 给按钮挂上可配置的 Genie 菜单，并覆盖主题默认的蓝色高亮：
// 有效高亮改为中性浅色；指针移出面板后清除视觉预选，但菜单保持展开。
// 关闭仍由 mygo 原来的“再次点击按钮”或“点击外部”规则决定。
func GlassMenuButtonWith(c *ui.Context, trigger ui.Element, cfg GenieMenuConfig, style ...func(ui.Element)) {
	if cfg.Build == nil {
		return
	}
	st := ui.Local(trigger, menuLookKey{}, func() menuLookState { return menuLookState{} })
	if st == nil {
		return
	}
	held := ui.Local(trigger, genieStateKey{}, NewGenieState)
	if held == nil || *held == nil {
		return
	}
	genie := *held
	// 菜单横向对齐跟随按钮：GlassIconButton 记录的 align 决定贴左还是贴右；
	// 没有记录时按 ui.Start 处理，左对齐放不下时由 AttachTo 翻到右侧。
	if cfg.Align == ui.Start {
		if a := ui.Local(trigger, buttonAlignKey{}, func() ui.Align { return ui.Start }); a != nil {
			cfg.Align = *a
		}
	}
	gspec := cfg.Genie.normalized()
	// mygo 在按钮按下的那一刻就安排收起菜单，而 Clicked 要到抬起才为真；
	// 因此在事件阶段提前记下收起意图，让 Sync 同帧把面板挂回去。
	trigger.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			genie.BeginClose()
		}
		return false
	})
	// 先推进吸入进度；关闭时它暂时保持 Open 为真，让面板播完吸入形变。
	st.Open = genie.Sync(trigger, st.Open, gspec)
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

	opts := GenieMenuOptions(trigger, genie, cfg, itemStyle)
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
	trigger.PopoverMenuButton(cfg.Build, opts)
	// mygo 已回写本次的真实开合；据此记住点击意图并设定下一段动画。
	st.Open = genie.Commit(trigger, st.Open, gspec)
}
