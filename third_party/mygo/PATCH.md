# Gesktop 本地 MyGo fork

- Upstream: `github.com/egoist/mygo` v0.10.0
- Issue: https://github.com/egoist/mygo/issues/2556
- 目的：给桌面层窗口提供公开的 `DisableFocus` 选项，使窗口接收鼠标事件但不激活、不抢前台。

## 修改内容

- `window.go`
  - 新增公开字段 `WindowOptions.DisableFocus`
  - `platformOptions` 将其映射为 `Focusable: !o.DisableFocus`
- `internal/windows/window.go`
  - 非 focusable 窗口的 `WM_MOUSEACTIVATE` 返回 `MA_NOACTIVATE`
  - `Show()` 使用 `SW_SHOWNOACTIVATE`，不再调用 `SetForegroundWindow`
  - `Focus()` / `Blur()` 对非 focusable 窗口 no-op
- `internal/windows/surface.go`、`internal/windows/pointer.go`
  - 非 focusable 窗口在鼠标/触摸按下时不调用 `SetFocus`
- `internal/windows/app.go`
  - `appController.Activate()` 跳过非 focusable 窗口
- `internal/windows/menu.go`
  - 非 focusable 窗口不接管菜单键盘

## 删除条件

upstream 正式支持 `DisableFocus` 或等价能力后：

1. 删除 `third_party/mygo`
2. 删除 `go.mod` 里的 `replace github.com/egoist/mygo => ./third_party/mygo`
3. 升级 `github.com/egoist/mygo` 到包含该能力的版本
