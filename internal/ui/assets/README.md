# 顶栏 SVG 图标规范

本目录存放 Gesktop 顶栏/面板使用的 SVG 图标。图标通过 `internal/ui/bar_root.go` 等位置的 `//go:embed assets/*.svg` 加载，并由 `ui.MustParseSVG` 解析。

## 统一规范

- **画布**：统一使用 `viewBox="0 0 24 24"`，包含 `xmlns="http://www.w3.org/2000/svg"`。不要写死 `width/height`，让渲染尺寸由 UI 布局控制。
- **线宽与端点**：常规线性图标统一 `stroke-width="2" stroke-linecap="round" stroke-linejoin="round"`，颜色使用 `currentColor`，跟随主题文字颜色。
- **视觉占比**：主体内容尽量落在 20x20 安全区（距边约 2）。同类图标在相同渲染尺寸下应有一致的视觉重量，避免某个图标明显偏小或贴边。
- **填充**：默认 `fill="none"`。仅在语义需要的实心节点使用 `fill="currentColor" stroke="none"`（如 WiFi 圆点、电量填充块、品牌图标眼睛）。
- **状态变体**：同组图标（`wifi-1~4/off`、`volume-*`、`battery-*`）保持几何中心、线宽、圆点/关键形状大小一致，只改变有效层级或状态。
- **禁用/关闭态**：优先弱化原形状（如 `opacity="0.35"`）再叠加状态标记（如斜线），不要换成不相关造型。

## 特殊图标

- `menu-black.svg` / `menu-white.svg`：品牌/主菜单图标，保留现有造型和固定色语义；仍需遵守 viewBox 规范，不写死宽高。若调整该图标造型，需同步评估 `resources/icon.png`（应用图标来源见 `docs/PROJECT_CONTEXT.md`）。

## 新增图标检查清单

1. 文件放在 `internal/ui/assets/`，命名使用小写 kebab-case。
2. 确认 `viewBox="0 0 24 24"`、无硬编码 `width/height`、线宽符合规范。
3. 在 17x17（顶栏按钮）和 15x15（指标）渲染尺寸下检查视觉大小是否与现有图标一致。
4. 在 `internal/ui/bar_root.go` 添加 `//go:embed` 与 `ui.MustParseSVG`，并在使用处接入。
5. 需要时补充/更新 `internal/ui/icons_test.go` 等测试。
6. 运行 `go tool mygo build -skip-installer -o bin/debug` 验证构建。
