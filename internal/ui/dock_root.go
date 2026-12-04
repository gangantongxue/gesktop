package desktopui

import (
	_ "embed"
	"strings"

	"gesktop/internal/dock"
	"gesktop/internal/ui/components"
	"gesktop/internal/wallpaper"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/trash-empty.svg
var trashEmptySVG []byte

//go:embed assets/trash-full.svg
var trashFullSVG []byte

var (
	iconTrashEmpty = ui.MustParseSVG(trashEmptySVG)
	iconTrashFull  = ui.MustParseSVG(trashFullSVG)
)

// DockItem 是 Dock 上的一个图标。桌面控制器负责填充图标位图与运行状态，
// 视图本身不做应用枚举，因此可以独立渲染与测试。
type DockItem struct {
	ID      string
	Name    string
	Path    string
	AUMID   string
	Icon    *ui.Bitmap
	Pinned  bool
	Running bool
}

// DockDrag 是 Dock 内部拖拽携带的值：来源 ID 与来源分区。
type DockDrag struct {
	ID     string
	Pinned bool
}

// DockView 是底部 Dock 的视图状态，只在主线程读写。
type DockView struct {
	// ScreenW/ScreenH 是整屏 DIP 尺寸，用于裁剪与 Dock 位置对应的壁纸。
	ScreenW float32
	ScreenH float32
	// OriginX/OriginY 是 Dock 窗口左上角在屏幕坐标系里的 DIP 位置。
	OriginX float32
	OriginY float32

	Pinned  []DockItem
	Running []DockItem
	// TrashFull 决定回收站图标是空是满。
	TrashFull bool

	OnActivate    func(item DockItem)
	OnContextMenu func(item DockItem)
	OnOpenTrash   func()
	// OnMove 在把一个图标拖到另一个图标上时调用；控制器负责改写配置并持久化。
	OnMove func(srcID string, srcPinned bool, dstID string, dstPinned bool)
	// OnCross 在把图标拖到分割线上时调用：跨过分割线即切换常驻状态。
	OnCross func(srcID string, srcPinned bool)

	// hovered 是上一帧指针所在图标的序号；-1 表示不在任何图标上。
	// 悬停放大需要知道相邻图标的距离，只能用上一帧的结果。
	hovered int
	// hoverPrev 是本帧渲染期间使用的悬停序号：整帧都用同一个值，
	// 否则先画的图标用旧值、后画的用新值，左右会不对称地闪一下。
	hoverPrev int
	started   bool
	// pending 收集渲染期间发起、但要等本帧画完才能执行的动作：
	// 拖拽改序会替换 Pinned/Running，边遍历边改会画出混合的新旧列表。
	pending []func()
}

// HoveredIndex 返回上一帧指针所在图标的序号；-1 表示不在任何图标上。
func (v *DockView) HoveredIndex() int {
	if v == nil {
		return -1
	}
	return v.hovered
}

// ClearHover 清掉悬停状态，用于图标数量变化后重新计算放大。
func (v *DockView) ClearHover() {
	if v != nil {
		v.hovered = -1
	}
}

// Render 绘制玻璃 Dock、常驻区、运行区与回收站。
func (v *DockView) Render(c *ui.Context) {
	applyFont(c)
	// 窗口本身是透明的；页面根如果沿用主题底色，玻璃上方的余量和
	// 圆角外会露出一整块白色矩形，所以根背景必须清成透明。
	c.Root().Background(ui.Transparent)
	if !v.started {
		v.started = true
		v.hovered = -1
	}
	// 整帧都用上一帧的悬停序号：先画的和后画的取同一个值，
	// 否则同一次悬停会让左右两侧不对称地放大。
	v.hoverPrev = v.hovered
	width, height := c.Size()
	if width <= 0 || height <= 0 {
		width = dock.WindowWidth(len(v.Pinned), len(v.Running))
		height = dock.HeightDIP + dock.WindowHeadroomDIP
	}
	if v.ScreenW <= 0 || v.ScreenH <= 0 {
		v.ScreenW, v.ScreenH = width, height
	}

	radius := float32(dock.RadiusDIP)
	spec := barGlassSpec(radius)

	ui.Box(c).Fill().Children(func() {
		// 背景层：只覆盖玻璃表面所在的矩形，并裁成圆角。
		// 上方的 WindowHeadroomDIP 保持透明，给悬停放大留出空间。
		ui.Box(c).Absolute().Left(0).Top(dock.WindowHeadroomDIP).
			Size(width, dock.HeightDIP).
			ClipInset(0, 0, 0, 0, radius).Children(func() {
			drawBackgroundAt(c, wallpaper.Current(),
				-v.OriginX, -(v.OriginY + dock.WindowHeadroomDIP),
				v.ScreenW, v.ScreenH)
			components.GlassSurface(c, spec, nil).
				FillWidth().Height(dock.HeightDIP).Radius(radius)
		})

		// 图标层不裁剪，缩放后的图标才能向上越过玻璃边缘。
		row := ui.Row(c).Absolute().Left(0).Top(dock.WindowHeadroomDIP).
			Width(width).Height(dock.HeightDIP).
			Padding(0, dock.PaddingXDIP).Gap(dock.GapDIP).
			AlignItems(ui.Center).Justify(ui.Center)
		row.Children(func() {
			index := 0
			found := false
			for _, item := range v.Pinned {
				if v.renderItem(c, item, index, true) {
					found = true
				}
				index++
			}
			if len(v.Pinned)+len(v.Running) > 0 {
				v.renderDivider(c)
			}
			for _, item := range v.Running {
				if v.renderItem(c, item, index, false) {
					found = true
				}
				index++
			}
			if v.renderTrash(c, index) {
				found = true
			}
			// 指针落在图标之间的空隙时仍保持放大，避免 Dock 忽大忽小。
			if found {
				// renderItem 已把 hovered 更新为当前图标。
			} else if !row.Hovered() {
				v.hovered = -1
			}
		})
	})

	// 拖拽改序等动作排到本帧画完再执行：它们会替换 Pinned/Running，
	// 边遍历边改会画出新旧混合的列表。
	if len(v.pending) > 0 {
		for _, fn := range v.pending {
			fn()
		}
		v.pending = nil
	}
}

// renderDivider 画常驻区与运行区之间的分割线，并给它一块加宽的透明投放区：
// 拖到这条线上即切换常驻状态，所以另一侧为空时也能完成跨区拖拽。
func (v *DockView) renderDivider(c *ui.Context) {
	t := c.Theme()
	divider := ui.Box(c).Width(dock.DividerWidthDIP).Height(34).
		Radius(dock.DividerWidthDIP / 2).
		Background(t.Border).Shrink(0)
	if v.OnCross != nil {
		// 线本身只有 1 DIP，向左右各借 9 DIP 当投放热区；绝对定位子元素
		// 不参与布局，因此不会改变图标中心和窗口宽度。
		divider.Children(func() {
			hit := ui.Box(c).Absolute().Left(-9).Top(0).Size(19, 34)
			if src, ok := ui.Drop[DockDrag](hit); ok && src.ID != "" {
				id, pinned := src.ID, src.Pinned
				v.pending = append(v.pending, func() { v.OnCross(id, pinned) })
			}
		})
	}
}

// renderItem 绘制一个应用图标，返回指针本帧是否停在它上面。
func (v *DockView) renderItem(c *ui.Context, item DockItem, index int, pinned bool) bool {
	b := v.iconButton(c, item, index)
	b.Drag(DockDrag{ID: item.ID, Pinned: pinned})
	if src, ok := ui.Drop[DockDrag](b); ok && v.OnMove != nil && src.ID != item.ID {
		// 排队到本帧画完：立即改列表会打断正在进行的遍历。
		srcID, srcPinned, dstID, dstPinned := src.ID, src.Pinned, item.ID, pinned
		v.pending = append(v.pending, func() {
			v.OnMove(srcID, srcPinned, dstID, dstPinned)
		})
	}
	if v.OnContextMenu != nil && b.RightClicked() {
		// 右键菜单会接管消息循环，排到本帧之后再弹。
		item := item
		v.pending = append(v.pending, func() { v.OnContextMenu(item) })
	}
	if v.OnActivate != nil && b.Clicked() {
		// 启动应用（ShellExecute）可能要读盘，同样不放在渲染里。
		item := item
		v.pending = append(v.pending, func() { v.OnActivate(item) })
	}
	if b.Hovered() {
		v.hovered = index
		return true
	}
	return false
}

// iconButton 构建带经典 Dock 放大效果的应用图标。
func (v *DockView) iconButton(c *ui.Context, item DockItem, index int) ui.Element {
	b := ui.ButtonBase(c).Key("dock:" + item.ID).
		Width(dock.IconSizeDIP).Height(dock.IconSizeDIP).
		Padding(0).Radius(10).Shrink(0).
		Justify(ui.Center).AlignItems(ui.Center).
		Tooltip(item.Name)
	if item.Running {
		b.Description(item.Name + "（正在运行）")
	} else {
		b.Description(item.Name)
	}
	b.Children(func() {
		if item.Icon != nil {
			ui.Image(c, item.Icon).Size(dock.IconSizeDIP, dock.IconSizeDIP).Radius(10)
		} else {
			ui.Box(c).Size(dock.IconSizeDIP, dock.IconSizeDIP).Radius(12).
				Background(c.Theme().Surface).Justify(ui.Center).AlignItems(ui.Center).
				Children(func() {
					ui.Text(c, initial(item.Name)).FontSize(20)
				})
		}
		if item.Running {
			ui.Box(c).Absolute().Left(dock.IconSizeDIP/2-2).
				Top(dock.IconSizeDIP-3).Size(4, 4).Radius(2).
				Background(c.Theme().Text)
		}
	})
	v.magnify(b, index)
	return b
}

// renderTrash 绘制回收站，返回指针本帧是否停在它上面。
func (v *DockView) renderTrash(c *ui.Context, index int) bool {
	icon := iconTrashEmpty
	tip := "回收站（空）"
	if v.TrashFull {
		icon = iconTrashFull
		tip = "回收站（有文件）"
	}
	b := ui.ButtonBase(c).Key("dock:trash").
		Width(dock.IconSizeDIP).Height(dock.IconSizeDIP).
		Padding(0).Radius(10).Shrink(0).
		Justify(ui.Center).AlignItems(ui.Center).
		Tooltip(tip).Description(tip)
	b.Children(func() {
		ui.Image(c, icon).Size(dock.IconSizeDIP-4, dock.IconSizeDIP-4)
	})
	v.magnify(b, index)
	if b.Clicked() && v.OnOpenTrash != nil {
		v.pending = append(v.pending, v.OnOpenTrash)
	}
	if b.Hovered() {
		v.hovered = index
		return true
	}
	return false
}

// magnify 按图标与悬停图标的距离设置缩放与层级。只改变视觉变换，不改变布局，
// 因此相邻图标不会互相推挤；层级保证放大中的图标盖住邻居，不被后画的图标裁掉。
// 整帧都用 hoverPrev，避免同帧内左右不对称。
func (v *DockView) magnify(e ui.Element, index int) {
	target := float32(1)
	if v.hoverPrev >= 0 {
		target = 1 + (dock.HoverMaxScale-1)*dockFalloff(absInt(index-v.hoverPrev))
		e.ZIndex(100 - absInt(index-v.hoverPrev))
	}
	scale := e.AnimateTo("dock-scale", target, ui.Bouncy)
	e.Scale(scale, scale).TransformOrigin(0.5, 1)
}

// dockFalloff 返回距离悬停图标 d 格时的放大权重，模拟 macOS Dock 的邻位联动。
func dockFalloff(d int) float32 {
	switch d {
	case 0:
		return 1
	case 1:
		return 0.62
	case 2:
		return 0.30
	case 3:
		return 0.10
	default:
		return 0
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// initial 返回名称的首个非空字符，用于图标缺失时的回退显示。
func initial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return string(r)
	}
	return "?"
}
