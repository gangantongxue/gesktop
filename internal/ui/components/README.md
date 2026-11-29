# 液态玻璃组件

本包把 mygo 的 `plugins/glass` 封装成 Gesktop 的项目级组件，并把苹果的 Liquid Glass 使用规则编码进 API。它只依赖 `mygo/ui` 和 `plugins/glass`，不新增依赖、不自研 shader、不使用 `Native: true`。

## 快速开始

玻璃采样的是**同一帧中画在它下面、已绘制的窗口内容**，不是系统桌面本身，所以玻璃元素必须在背景之后构建。本项目的 `internal/ui/root.go` 先用 `drawWallpaper` 画系统壁纸，再放玻璃状态栏；独立视图可以用 `Backdrop` 提供背景：

```go
import (
	"gesktop/internal/ui/components"

	"github.com/egoist/mygo/ui"
)

func MyView(c *ui.Context) {
	components.Backdrop(c, components.BackdropOptions{
		From:  ui.RGB(22, 26, 44),
		To:    ui.RGB(86, 38, 92),
		Angle: 45,
		Orbs: []components.BackdropOrb{
			{X: -80, Y: -60, Size: 360, Radius: 180, Color: ui.RGBA(64, 156, 255, 0.55)},
		},
	})

	ui.Column(c).Fill().Center().Children(func() {
		components.GlassSurface(c, components.PanelSpec(), func(c *ui.Context) {
			ui.Text(c, "设置")
			components.GlassOverlayButton(c, components.ButtonSpec(), "打开", func() {})
		}).Size(420, 200)
	})
}
```

玻璃表面上的菜单按钮和弹出菜单：

```go
menu := components.GlassIconButton(c, icon, 24, "主菜单", "主菜单", ui.Start)
components.GlassMenuButton(c, menu, components.PanelSpec(), func(m *ui.Menu) {
	if m.Item("退出").Chosen() { /* ... */ }
})
```

需要换吸入方向或速度时用 `GlassMenuButtonWith`：

```go
components.GlassMenuButtonWith(c, menu, components.GenieMenuConfig{
	Glass: components.PanelSpec(),
	Genie: components.GenieSpec{
		Direction: components.GenieLeft, // 面板在按钮右侧，向左吸入
		Duration:  160 * time.Millisecond,
		AnchorGap: 2,
	},
	Build: func(m *ui.Menu) { m.Item("退出") },
})
```

## API

| API | 用途 |
|---|---|
| `GlassSurface(c, spec, build)` | 单块顶层玻璃面板；`build` 内放普通内容或薄覆盖按钮 |
| `GlassOverlayButton(c, spec, label, onClick)` | 玻璃表面的按钮：普通填充 + 细描边，不是第二层玻璃 |
| `GlassOverlayButtonBase(c, spec)` | 薄覆盖按钮基底，用于自定义图标或弹出菜单按钮 |
| `GlassMenuOptions(spec, style...)` | 让自绘弹出菜单的面板使用玻璃材质；`style` 可在主题绘制菜单行后调整字重等文字样式，高亮保持不变 |
| `GlassGroup(c, spec, panes...)` | 至多 8 个平铺 pane 合成一张玻璃表面，共享一次采样 |
| `Morph(c, spec, from, to, open, build)` | 单个玻璃元素在两种状态间变形，用于展开动画 |
| `Genie(e, state, spec)` / `GeniePanel` / `GenieMenuOptions(trigger, state, cfg, style...)` | 通用吸入动画：shader 把玻璃采样、边缘高光和面板内容一起沿指定方向抽吸；无旋转，两侧随吸入持续横向收窄，出现为倒放，全程真玻璃 |
| `GlassMenuButton(c, trigger, spec, build, style...)` / `GlassMenuButtonWith(c, trigger, cfg, style...)` | 菜单按钮接入层：默认向上吸入、260ms、2 DIP 间距；`With` 版本可配置方向、速度，并把面板边框对齐到按钮的可点击区域边缘 |
| `Inhale(e, spec)` / `DefaultInhaleSpec()` | 通用备选动画：退场 `EaseIn` 收缩淡出，入场按同一路径 `EaseOut` 倒放；只动 transform 与 opacity |
| `Backdrop(c, opts)` | 带 `.Cache()` 的静态背景层，给玻璃提供可折射内容 |
| `PanelSpec` / `ToolbarSpec` / `ChipSpec` / `ButtonSpec` / `LensSpec` | 命名预设，集中圆角、tint、clarity、padding |
| `Quality` | `QualityFull` / `QualityLite` / `QualityAuto` |

`Spec` 可调字段：`Quality`、`Style`、`Tint`、`Clarity`、`MinClarity`、`Radius`、`Padding`、`Gap`、`Merge`、`Interactive`。

`Clear` 材质通透但不自带对比度补偿。给 `Tint` 设一个低 alpha 的浅色，mygo 会在其 shader 里把玻璃整体轻微抬亮，对亮、暗壁纸都生效；Lite 档按同样的 alpha 混入纯色填充。

## Genie 吸入动画

`Genie` 是通用组件，不绑定某一个菜单：把跨帧存活的 `*GenieState` 传给任意 `ui.Element` 即可。`GeniePanel` 额外处理真玻璃材质，`GenieMenuOptions` / `GlassMenuButtonWith` 负责把面板贴到触发按钮上。

| 字段 | 含义 |
|---|---|
| `Direction` | `GenieAuto`（默认，按按钮与面板实际位置推导）、`GenieUp`（面板在按钮下方，向上吸入）、`GenieDown`、`GenieLeft`、`GenieRight`。名字指**吸入朝向**，因此面板总在相反一侧。窗口边缘导致菜单翻转时，`Auto` 仍会朝按钮吸入 |
| `Duration` | 动画时长；值越小越快，`160ms` 比默认 `260ms` 快。不另设互相冲突的 `Speed` 字段 |
| `AnchorGap` | 收束点相对按钮对应边、朝面板方向偏移的 DIP，同时作为面板与按钮的间距 |
| `AnchorX/AnchorY` | 触发按钮尚无布局时的面板局部坐标回退值 |
| `NearClose/FarClose` | 靠锚点一侧与远侧横向收成点的时间位置（0~1）；两侧都从动画开始收窄，近侧先收完 |

横向对齐规则由组件内部统一处理，调用方不需要为每个菜单单独调整：

1. 按钮 `ui.Start`（默认）：菜单贴按钮可点击区域的左边。
2. 按钮 `ui.End`：菜单贴按钮可点击区域的右边。
3. 按钮 `ui.Center`：菜单中心对齐按钮中心。
4. 未指定对齐方式时按左对齐处理。
5. 左对齐在窗口右侧空间不足时，mygo 的 `AttachTo` 自动翻转为右对齐，继续贴按钮右边缘。

`GlassIconButton` 会把创建时的 `align` 记录在按钮上，`GlassMenuButtonWith` 自动读取并写入 `GenieMenuConfig.Align`；因此只要按钮通过 `GlassIconButton` 创建，菜单就会跟随按钮的左/右/居中布局。对齐基准是按钮盒，也就是用户点击和悬停高亮覆盖的区域；需要额外对齐到图标等可见内容时，可显式设置 `GenieMenuConfig.VisualInset`。

几何约束：形变只有沿收束轴的位移和横向的持续收窄，没有旋转或斜切；动画期间不切换材质、不出现 Full→Lite→Full 降级，出现动画是吸入动画的时间倒放。帧请求完全交给 `AnimateTo`，静息时不请求帧。

## 硬性约束

1. **禁止玻璃叠玻璃**。玻璃只作为顶层表面；放在玻璃上的按钮、标签用 `GlassOverlayButton` 或 `GlassOverlayButtonBase` 实现。真实嵌套既不符合苹果规范，也更贵。
2. **`GlassGroup` 最多 8 个 pane**，这是 mygo shader 的硬上限；超过会直接 panic。Group 只适合相邻平铺控件，不适合把按钮放进面板内部。
3. **大面板 `Clarity ≥ 0.5`**。`PanelSpec()` 已设置 `MinClarity: 0.5`；确实需要覆盖时把 `MinClarity` 设为 0。
4. **动小不动大**。动画只驱动小玻璃（lens / chip / button）或背景，大面板保持静止；静息时不能有任何 `Loop` 持续请求帧。弹出面板默认用 `Genie`：玻璃 shader 在形变后的坐标上读取 backdrop 与内容，动画期间不再降级材质；`Inhale` 作为低成本备选保留。
5. **玻璃下方必须有已绘制内容**。本项目用 `drawWallpaper` 画系统壁纸；独立视图可用 `Backdrop`（带 `.Cache()`）。需要动画的内容另放一层，不要塞进 `Backdrop`。
6. **不用 `Native: true`**。项目没有 WebView 且窗口不透明；组件统一走 shader 路径，三端表现一致，也避开 Windows Acrylic 合成开销。
7. **低占用场景用 Lite 档**。Lite 只画填充和描边，完全不产生 backdrop effect。

## 画质档位

| 档位 | 行为 |
|---|---|
| `QualityFull` | mygo shader 玻璃，完整 backdrop 模糊与折射 |
| `QualityLite` | 半透明填充 + 1px 描边，零 backdrop pass |
| `QualityAuto` | 默认等价于 Full；设置 `GESTKOP_GLASS_QUALITY=lite` 时切到 Lite |

系统开启「减少透明效果」时，mygo 自身会把 Full 档降级为无 effect 的不透明绘制，这与 Lite 档方向一致。

## 性能上限摘要

| 类型 | 推荐上限 | 硬上限 |
|---|---:|---:|
| 静止大面板 | 8 | 16 |
| 同时被动画触发重绘的大面板 | 4 | 8 |
| 同时动画的小玻璃控件 | 8 | 16 |
| `GlassGroup` pane | 8 | 8 |
| 两层玻璃嵌套 | 0 | 0 |

静止场景不请求任何帧；真实窗口动画帧耗时 P95 约 2.6 ms、最大 5.9 ms。完整数据、测试环境与结论见 [性能报告](../../../docs/glass-performance.md)。

## 文件

- `glass.go`：组件实现、Spec 预设、材质档位
- `glass_test.go`：功能、上限与降级测试
