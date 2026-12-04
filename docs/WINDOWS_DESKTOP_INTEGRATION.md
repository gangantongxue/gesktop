# Gesktop Windows 桌面集成技术指导

**文档状态**：M1–M4 已实现；待 Windows 11 26H2 手工验收（M0 探针保留，M5 未做）  
**适用平台**：Windows 11（当前开发机：Windows 11 家庭版 中文版 / 26H2 / Build 26300.9974 / Home China）  
**技术栈**：Go + `github.com/egoist/mygo` + MyGo Native UI  
**核心约束**：不使用 WebView；资源占用尽可能低；Windows 优先；开发阶段退出时必须恢复原桌面

**实现状态**

- 壁纸窗口与顶栏窗口已拆分；顶栏注册为顶部 AppBar，菜单改为独立 focusable flyout。
- 任务栏硬隐藏（运行期间关闭 auto-hide + `SW_HIDE` + SPI 工作区）、v2 状态文件、`--restore`、`--safe-mode`、单实例和文件日志已实现。
- guard 会快照并关闭 Windows 原生 Snap Layouts 顶部拖拽布局条和最大化按钮布局浮层（`EnableSnapBar`、`EnableSnapAssistFlyout`），退出时恢复原值。
- 全屏策略、进程名单、`fullscreen-policy.json`、`Ctrl+Alt+B` 热键已实现。
- `third_party/mygo` 的 `DisableFocus` fork 保留；`OnNativeMessage` 未加入，AppBar 使用 `SetWindowSubclass`。
- 已完成 `mygo build` 产物构建和核心冒烟：`--safe-mode` 启动、正常启动、任务栏硬隐藏（关闭 auto-hide + `SW_HIDE`，运行期间 `IsWindowVisible=false` 且鼠标触底不唤出）、顶部 AppBar 工作区（150% DPI 下 top=48）、顶栏窗口 2560x48、强杀主进程后 guard 恢复任务栏并删除状态文件。
- 尚未完成 26H2 上的完整 F/R/D/A 手工验收，尤其是 flyout 焦点、视频/游戏切换和独占全屏。

**修订记录**

| 日期 | 版本 | 说明 |
|---|---|---|
| 2026-11-30 | v0.1 | 初稿；确定“保留 Explorer + 独立顶栏 + 任务栏 auto-hide + 游戏全屏让位”的路线 |
| 2026-11-30 | v0.1.1 | 修正系统识别：当前系统是 Windows 11 26H2，不是 Windows 10；补充 26H2 验证注意事项 |
| 2026-11-30 | v0.1.2 | 任务栏 guard 改为 `TaskbarCreated` + `SetWinEventHook` + 60s watchdog；2s 轮询仅作为事件机制失败时的降级 |
| 2026-11-30 | v0.2 | 实现 M1–M4：窗口拆分、AppBar、auto-hide/工作区、全屏策略、flyout、`--restore`/`--safe-mode`、日志；待手工验收 |
| 2026-12-03 | v0.3 | 任务栏改为硬隐藏：运行期间清除 `ABS_AUTOHIDE`，避免鼠标触底唤出；工作区改由 `SPI_SETWORKAREA` 维护 |

> **系统识别注意**
>
> 本机 `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProductName` 和
> `Get-ComputerInfo.WindowsProductName` 返回 `Windows 10 Home China`，
> `WindowsVersion` 返回 `2009`。这些是 Windows 11 的兼容字符串，不能用来判断系统版本。
>
> 可靠判断：
>
> - `Win32_OperatingSystem.Caption` / `OsName` = `Microsoft Windows 11 家庭版 中文版`
> - `BuildNumber = 26300`
> - `DisplayVersion = 26H2`
> - `EditionID = CoreCountrySpecific`（Home China）
>
> 代码中判断 Windows 11 应使用 `RtlGetVersion` 的 `dwBuildNumber >= 22000`，
> 不要使用 `ProductName`。Windows 11 仍然报告主版本 `10.0`，这是正常的。

---

## 0. 决策摘要

| 决策 | 结论 |
|---|---|
| 是否替换 Windows Shell | **否** |
| 是否继续单窗口全屏 app | **否**；壁纸保留全屏窗口，顶栏拆独立窗口 |
| 顶栏实现 | 独立 32 DIPs 窗口，`Panel + DisableFocus`，注册为顶部 AppBar，topmost |
| 顶栏在普通/最大化窗口 | 始终可见 |
| 顶栏在视频全屏 | 尽量保留；无边框全屏由 topmost 覆盖，独占全屏无法保留 |
| 顶栏在游戏全屏 | **隐藏 + 注销 AppBar + 去掉 topmost**，把整个屏幕交给游戏 |
| 游戏/视频判定 | 前台窗口 + 显示器覆盖 + 进程名单 + `SHQueryUserNotificationState`，事件驱动 + 防抖 |
| 底部任务栏 | 运行期间清除 `ABS_AUTOHIDE` + `ShowWindow(SW_HIDE)`；退出恢复原 `ABM_GETSTATE` |
| 工作区 | 由程序用 `SPI_SETWORKAREA` 维护主屏底部；顶部由 AppBar 预留 |
| 菜单 | 独立 `mygo.NewFlyout`，`Focusable: true`，不再用窗口内 `PopoverMenuButton` |
| MyGo fork | 保留 `DisableFocus`；上游 issue #2556 仍 open；不要现在删除 |
| 反作弊 | 不注入、不 hook 游戏、不修改游戏窗口；检测到游戏就完全让出屏幕 |

**一句话架构**：

> 保留 Explorer；壁纸窗口继续全屏沉底；顶栏拆成独立 topmost AppBar；
> 任务栏运行期间关闭 auto-hide 并硬隐藏窗口；视频全屏保留顶栏，游戏全屏注销 AppBar 并完全让位。

---

## 1. 目标与非目标

### 1.1 目标

1. 平时（普通窗口、最大化窗口）顶部 32px 状态栏始终可见。
2. 视频软件全屏时，尽量保留顶栏；顶栏覆盖在视频上方，或视频从 32px 以下开始。
3. 游戏全屏时，顶栏完全消失，游戏获得整个显示器，包括顶部 32px 和底部任务栏区域。
4. Windows 任务栏在 Gesktop 运行期间始终隐藏，不能因为 Explorer 重启、全屏切换、Alt+Tab 而闪回。
5. 退出 Gesktop 时恢复：
   - 任务栏原可见性；
   - 原 auto-hide / always-on-top 状态；
   - 原工作区；
   - 顶栏 AppBar 注销。
6. 崩溃恢复：
   - 主进程崩溃，guard 恢复；
   - guard 崩溃，主进程恢复并退出；
   - 两者都被强杀，下次启动或 `--restore` 恢复；
   - 系统重启后，会话级状态自然消失；持久化的 auto-hide 由下次启动恢复。
7. 性能：
   - 不做 500ms/2s 任务栏轮询；事件驱动 + 60s watchdog，2s 仅在事件机制失败时降级；
   - 不做每帧前台窗口检测；
   - 不做全屏透明窗口；
   - 不做周期性 `SetWindowPos` / `SPI_SETWORKAREA`。

### 1.2 非目标

- 不替换 Explorer Shell。
- 不实现完整 Windows Shell（开始菜单、搜索、通知中心、任务栏替代）。
- 不覆盖独占全屏游戏（技术上不可行，除非注入）。
- 不使用 DirectX/Vulkan overlay 注入。
- 不使用 WebView。
- 不修改游戏窗口样式、不 hook 游戏进程、不读取游戏内存。

---

## 2. 术语

| 术语 | 含义 |
|---|---|
| AppBar | Application Desktop Toolbar，Windows 官方的桌面工具栏机制，任务栏本身就是一个 AppBar |
| 工作区 / work area | `MONITORINFO.rcWork`，显示器减去任务栏/AppBar 后可用于最大化窗口的区域 |
| topmost | `WS_EX_TOPMOST`，位于普通窗口之上 |
| tool window | `WS_EX_TOOLWINDOW`，不在任务栏/Alt+Tab 中显示 |
| 非激活窗口 | `WS_EX_NOACTIVATE`，点击不激活、不抢前台 |
| 独占全屏 / FSE | Fullscreen Exclusive，游戏独占显示器和 GPU，DWM 不参与合成 |
| 无边框全屏 / FSO | Borderless fullscreen 或 Fullscreen Optimizations，DWM 合成，窗口铺满 `rcMonitor` |
| 最大化窗口 | 使用 `rcWork`，通常包含标题栏，顶部从工作区开始 |
| DWM | Desktop Window Manager，Windows 合成器 |
| guard | 独立进程，负责快照/隐藏/恢复任务栏和工作区 |

---

## 3. 最终架构

### 3.1 窗口分层

```text
┌─────────────────────────────────────────────────────┐
│ Top Bar (独立 HWND, 32 DIPs)                         │
│  - WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE│
│  - AppBar ABE_TOP，预留 32px                          │
│  - 绘制壁纸顶部 32px + 玻璃状态栏                      │
│  - 游戏全屏时：隐藏 + ABM_REMOVE                       │
├─────────────────────────────────────────────────────┤
│ 普通应用 / 最大化窗口 / 视频全屏                       │
│  - 使用 Explorer 工作区                                │
│  - 正常/最大化：从 y=32 开始，底部到屏幕底              │
│  - 无边框全屏：用 rcMonitor，顶栏 topmost 覆盖           │
├─────────────────────────────────────────────────────┤
│ Dock (独立 HWND，底部居中悬浮)                          │
│  - WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE│
│  - 不注册 AppBar、不预留底部工作区                       │
│  - 宽度随图标数变化，SetWindowPos 重新居中               │
│  - 任意全屏策略下隐藏                                   │
├─────────────────────────────────────────────────────┤
│ Wallpaper Window (现有全屏窗口)                        │
│  - Frameless | FullScreen | HWND_BOTTOM               │
│  - DisableFocus                                       │
│  - 只画壁纸，不画顶栏                                  │
└─────────────────────────────────────────────────────┘
```

### 3.2 关键几何

正常状态（任务栏 auto-hide + 顶部 AppBar）：

```text
rcMonitor = [0, 0, W, H]
rcWork    = [0, 32, W, H]
```

游戏全屏状态（顶栏注销 + 任务栏 auto-hide）：

```text
rcMonitor = [0, 0, W, H]
rcWork    = [0, 0, W, H]
```

视频全屏状态：

- 如果视频窗口使用 `rcWork`：从 y=32 开始，顶栏可见，底部到 H；
- 如果视频窗口使用 `rcMonitor`：覆盖 0..H，顶栏 topmost 覆盖顶部 32px；
- 如果视频是独占全屏：顶栏不可见，和游戏一样由系统接管。

### 3.3 为什么必须拆窗口

当前状态栏是 `internal/ui/root.go` 中 `Root` 绘制的 32px 内容，和壁纸在同一个全屏窗口里：

- 窗口 `AlwaysOnTop=false`，启动时 `SetWindowPos(HWND_BOTTOM)`；
- `DisableFocus` 只阻止激活，不阻止遮挡；
- 其他最大化/全屏窗口在它上面，就会覆盖 32px；
- 把整个窗口设为 topmost 会盖住所有应用/游戏，违反“其他应用可以覆盖 Gesktop”的目标。

因此：

- **顶部 32px 必须有独立 HWND**，才能单独 topmost；
- **底部 48px 是任务栏 AppBar 工作区问题**，和顶栏拆不拆无关；
- 两个问题必须分别修。

---

## 4. 进程与消息模型

### 4.1 进程

| 进程 | 职责 |
|---|---|
| `gesktop.exe` 主进程 | 壁纸窗口、顶栏窗口、菜单 flyout、全屏策略 |
| `gesktop.exe --taskbar-guard` | 任务栏/auto-hide/工作区快照与恢复、Explorer 重启监听 |
| `gesktop.exe --restore` | 不启动 UI，只恢复状态文件，用于手动救援 |
| `gesktop.exe --safe-mode` | 不隐藏任务栏、不注册 AppBar，仅壁纸 + topmost 顶栏，用于排查问题 |

主进程和 guard 通过状态文件 + stdout `READY` 协作，沿用当前模式。

### 4.2 线程

- MyGo UI 主线程：窗口创建、绘制、AppBar 注册、策略应用。
- guard：独立进程，自己的消息循环/事件监听。
- 全屏策略的事件回调：`SetWinEventHook` 回调运行在系统线程；只做轻量记录，`PostMessage` / `RunOnMain` 到主线程执行窗口操作。
- 不要在 WinEvent 回调里直接 `ShowWindow` / `ABM_REMOVE`，避免重入/死锁。

### 4.3 原生消息

MyGo 目前没有公开的 `OnNativeMessage` / WndProc hook。顶栏 AppBar 需要接收：

- `ABM_NEW` 注册时指定的回调消息（`ABN_POSCHANGED`、`ABN_FULLSCREENAPP`、`ABN_STATECHANGE`）；
- `TaskbarCreated`；
- `WM_DISPLAYCHANGE`、`WM_DPICHANGED`。

实现方式二选一：

1. **`SetWindowSubclass`（推荐，先不改 MyGo）**
   - 在 `internal/desktop/bar_appbar_windows.go` 对 `win.NativeHandle()` 调用 `SetWindowSubclass`；
   - Go 回调通过 `syscall.NewCallback` 创建，全局只创建一次；
   - 回调末尾调用 `DefSubclassProc`；
   - 注册消息用 `RegisterWindowMessageW("GesktopAppBar")`；
   - 回调里只做 `PostMessage` 到主线程或设置原子标志，不在回调里做重活。

2. **给 MyGo 增加 `Window.OnNativeMessage`（上游更干净）**
   - 在 `internal/windows/window.go` 的 `message` 入口前转发给用户回调；
   - 需要定义消息过滤/返回值语义；
   - 适合后续 upstream，不是第一阶段必须。

### 4.4 单实例

- 使用 `Local\Gesktop` mutex；
- 第二个实例启动时：
  - 如果主实例存在，提示已运行并退出；
  - 如果带 `--restore`，只做恢复，不创建 UI；
- 避免两个实例互相抢任务栏/工作区/auto-hide 状态。

---

## 5. 顶栏实现

### 5.1 窗口创建

建议使用 MyGo 的 `Panel` + `DisableFocus`，不新增公开选项：

```go
bar := mygo.NewWindow(mygo.WindowOptions{
    Title:        "Gesktop Bar",
    Frameless:    true,
    Width:        monitorWidth,
    Height:       32,
    X:            monitorLeft,
    Y:            monitorTop,
    Panel:        true,   // Windows: WS_EX_TOOLWINDOW | WS_EX_TOPMOST, SkipTaskbar
    DisableFocus: true,   // fork: WS_EX_NOACTIVATE + MA_NOACTIVATE + SW_SHOWNOACTIVATE
    Content:      ui.View(desktopui.BarRoot),
})
```

说明：

- `Panel` 在 Windows 上会加 `WS_EX_TOOLWINDOW | WS_EX_TOPMOST`，并强制 `SkipTaskbar`；
- `DisableFocus` 来自当前 fork，保证点击顶栏不抢焦点；
- `Panel` 的 `WS_EX_TOOLWINDOW` 让顶栏不出现在 Alt+Tab；
- 壁纸窗口如果仍出现在 Alt+Tab，需要单独加 `WS_EX_TOOLWINDOW`；`SkipTaskbar` 只删任务栏按钮，不保证 Alt+Tab。这个要实测，必要时给 MyGo 加 `ToolWindow` 选项或 fork 补样式。

### 5.2 AppBar 注册

使用 `SHAppBarMessage`：

```text
APPBARDATA abd;
abd.cbSize = sizeof(APPBARDATA);
abd.hWnd = barHwnd;
abd.uCallbackMessage = RegisterWindowMessageW(L"GesktopAppBar");
abd.uEdge = ABE_TOP;

SHAppBarMessage(ABM_NEW, &abd);

abd.rc = { monitor.left, monitor.top, monitor.right, monitor.top + barHeightPx };
SHAppBarMessage(ABM_QUERYPOS, &abd);
abd.rc.bottom = abd.rc.top + barHeightPx;
SHAppBarMessage(ABM_SETPOS, &abd);

SetWindowPos(barHwnd, HWND_TOPMOST,
    abd.rc.left, abd.rc.top,
    abd.rc.right - abd.rc.left, abd.rc.bottom - abd.rc.top,
    SWP_NOACTIVATE);
```

要点：

- `barHeightPx` 不是固定 32px，而是 `MulDiv(32, dpi, 96)`；AppBar 使用物理像素；
- `ABM_QUERYPOS` 会让系统避开任务栏/其他 AppBar；`ABM_SETPOS` 返回最终矩形；
- 多显示器时，每个显示器一个顶栏窗口/AppBar；第一阶段可以只做主屏，但工作区要处理所有显示器；
- 如果用户把任务栏移到顶部，系统会保证任务栏在最外层，顶栏会被挤下去；处理 `ABN_POSCHANGED` 重新布局。

### 5.3 回调处理

| 消息 | 处理 |
|---|---|
| `ABN_POSCHANGED` | 重新 `ABM_QUERYPOS` / `ABM_SETPOS`，重新 `SetWindowPos` |
| `ABN_FULLSCREENAPP` | 交给全屏策略引擎，不盲目让位；游戏则隐藏+注销，视频则保留 |
| `ABN_STATECHANGE` | 任务栏 always-on-top 变化；顶栏保持 topmost，必要时重新置顶 |
| `TaskbarCreated` | Explorer 重启；如果当前不是游戏状态，重新 `ABM_NEW` / `SETPOS` |
| `WM_DISPLAYCHANGE` | 重新枚举显示器、DPI、工作区；重建/重定位顶栏 |
| `WM_DPICHANGED` | 重新计算 `barHeightPx`；重新 `ABM_SETPOS` |

### 5.4 游戏状态：隐藏 + 注销 AppBar

这是关键：**只隐藏顶栏窗口但不注销 AppBar，顶部 32px 仍然被预留**。游戏如果使用 `rcWork`，顶部会留 32px 空隙，不能“将全部屏幕交给游戏”。

游戏进入时：

```text
1. 关闭菜单 flyout；
2. ShowWindow(barHwnd, SW_HIDE)；
3. SetWindowPos(barHwnd, HWND_NOTOPMOST, ...)；
4. SHAppBarMessage(ABM_REMOVE, &abd)；
5. 标记 barRegistered = false；
6. 验证 GetMonitorInfo().rcWork == rcMonitor（任务栏 auto-hide 已保证底部）。
```

游戏退出时：

```text
1. 重新计算显示器/DPI；
2. ShowWindow(barHwnd, SW_SHOWNOACTIVATE)；
3. SetWindowPos(barHwnd, HWND_TOPMOST, ...)；
4. ABM_NEW + ABM_QUERYPOS + ABM_SETPOS；
5. 标记 barRegistered = true；
6. 验证 rcWork.top == 32。
```

防抖：

- 进入游戏：150–250ms 内执行，尽快让出屏幕；
- 退出游戏：500–700ms 后再恢复，避免 Alt+Tab 抖动；
- 如果游戏快速切换/最小化，保持“隐藏”状态，直到前台稳定在非游戏窗口。

### 5.5 视频状态：保留顶栏

- 视频全屏时**不注销 AppBar**，顶栏保持 topmost；
- 如果视频使用 `rcWork`，它会从 y=32 开始，顶栏完全不遮挡；
- 如果视频使用 `rcMonitor`，顶栏覆盖顶部 32px；
- 如果视频是独占全屏，顶栏不可见（系统接管），不需要特殊处理；
- 可选配置：`mediaTopBar: "keep" | "autoHide"`，默认 `keep`，满足“尽量保留”。

### 5.6 AppBar 契约偏离说明

微软文档对 `ABN_FULLSCREENAPP` 的要求是：全屏应用打开时，AppBar **必须**降到 z-order 底部。  
来源：<https://learn.microsoft.com/en-us/windows/win32/shell/abn-fullscreenapp>

我们的策略是：

- **游戏**：遵守契约，隐藏 + 注销；
- **视频/未知非游戏**：不降到底部，保持 topmost，这是有意的偏离。

风险：

- 可能和视频软件的 topmost/全屏行为冲突；
- 视频使用独占全屏时无效；
- 某些全屏应用可能强制自己 topmost，顶栏会被盖住；
- 如果实测不稳定，回退配置 `alwaysYieldOnFullscreen=true`，所有全屏都让位。

### 5.7 多显示器 / DPI

- 每个显示器一个顶栏窗口；第一阶段可以只做主屏，副屏不预留顶部 32px；
- `barHeightPx = MulDiv(32, dpi, 96)`；
- AppBar 的 `rc` 使用物理像素；
- 处理 `WM_DPICHANGED` 后重新 `ABM_SETPOS`；
- 如果副屏任务栏被隐藏，副屏 `rcWork` 也应该是整屏；不要只处理主屏。

### 5.8 Explorer 重启

- AppBar 注册在 Explorer 内，Explorer 重启后丢失；
- 监听 `TaskbarCreated`：
  - 如果当前是 `Normal` / `MediaFullscreen`：重新 `ABM_NEW` + `SETPOS`；
  - 如果当前是 `GameFullscreen`：保持隐藏/注销，等游戏退出再注册；
- 重新注册后验证 `rcWork.top == 32`。

### 5.9 AppBar 崩溃/残留

- 官方要求退出前 `ABM_REMOVE`；
- 进程被强杀时，Explorer 可能在 HWND 销毁时清理，也可能留下工作区预留（历史上出现过）；
- guard 必须能恢复工作区快照；
- 启动时如果状态文件显示上次有 AppBar，先恢复工作区，再重新注册。

---

## 6. 全屏策略引擎

### 6.1 状态

```text
Normal          普通窗口/桌面：顶栏显示，AppBar 注册，topmost
MediaFullscreen 已知视频/浏览器全屏：顶栏显示，AppBar 注册，topmost
GameFullscreen  已知游戏/D3D 全屏/未知全屏：顶栏隐藏，AppBar 注销，非 topmost
```

### 6.2 判定信号

1. **前台窗口**
   - `GetForegroundWindow()`；
   - 排除 0、自己的进程、桌面 `Progman`/`WorkerW`、任务栏 `Shell_TrayWnd`/`Shell_SecondaryTrayWnd`、`Shell_Experience` 等系统窗口。

2. **是否铺满显示器**
   - `MonitorFromWindow(hwnd, MONITOR_DEFAULTTONEAREST)`；
   - `GetMonitorInfo().rcMonitor`；
   - 窗口矩形优先用 `DwmGetWindowAttribute(DWMWA_EXTENDED_FRAME_BOUNDS)`，排除不可见边框；
   - 与 `rcMonitor` 比较，允许 2px 误差；
   - 排除最小化 `IsIconic`、不可见 `IsWindowVisible`、cloaked `DWMWA_CLOAKED`。

3. **Shell 的全屏状态**
   - `SHQueryUserNotificationState()`：
     - `QUNS_RUNNING_D3D_FULL_SCREEN` → 游戏/独占全屏，最高优先级；
     - `QUNS_BUSY` / `QUNS_PRESENTATION_MODE` → 可能是视频/游戏，结合进程判断；
     - 其他 → 结合窗口/进程。
   - 文档：<https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shqueryusernotificationstate>

4. **进程名单**
   - `GetWindowThreadProcessId` + `OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION)` + `QueryFullProcessImageNameW`；
   - 只读进程名/路径，不读内存、不注入；
   - 内置默认名单：
     - 游戏：常见游戏 exe，或用户 `games` 列表；
     - 视频/浏览器：`chrome.exe`、`msedge.exe`、`firefox.exe`、`vlc.exe`、`mpv.exe`、`PotPlayerMini64.exe`、`mpc-hc64.exe`、`Video.UI.exe` 等；
   - 用户配置：`%APPDATA%\Gesktop\fullscreen-policy.json`：
     ```json
     {
       "games": ["game.exe"],
       "media": ["chrome.exe", "vlc.exe"],
       "unknownFullscreen": "game"
     }
     ```

5. **窗口样式辅助**
   - `WS_CAPTION` / `WS_THICKFRAME` 是否存在；
   - 无标题栏 + 铺满显示器 + 非媒体名单 → 更可能是无边框游戏；
   - 仅作为辅助，不作为唯一依据。

### 6.3 决策表

| 条件 | 决策 |
|---|---|
| `QUNS_RUNNING_D3D_FULL_SCREEN` | `GameFullscreen` |
| 进程在 `games` 名单 | `GameFullscreen` |
| 进程在 `media` 名单且铺满显示器 | `MediaFullscreen` |
| 铺满显示器 + 无标题栏 + 未知进程 | `GameFullscreen`（保守，保护反作弊） |
| 铺满显示器 + 有标题栏 + 未知进程 | `MediaFullscreen`（保守保留顶栏） |
| 其他 | `Normal` |

`unknownFullscreen` 默认 `"game"`，理由：误判为游戏的代价是“视频时顶栏消失”，误判为视频的代价是“游戏时顶栏覆盖，可能影响反作弊/性能”。前者更安全。

### 6.4 事件驱动

使用 `SetWinEventHook`，不要用 `SetWindowsHookEx`：

```text
SetWinEventHook(
    EVENT_SYSTEM_FOREGROUND,
    EVENT_SYSTEM_MINIMIZEEND,
    NULL,
    callback,
    0, 0,
    WINEVENT_OUTOFCONTEXT | WINEVENT_SKIPOWNPROCESS
)
```

可选：

- `EVENT_OBJECT_LOCATIONCHANGE`：只过滤当前前台窗口，用于检测全屏窗口尺寸变化；
- `EVENT_OBJECT_SHOW` / `EVENT_OBJECT_HIDE`：辅助；
- 这些事件可能很频繁，必须防抖，且只在主线程做一次判定。

防抖：

- 前台变化后 300ms 评估；
- 游戏进入：评估后 150ms 执行隐藏；
- 游戏退出：评估后 500ms 执行恢复；
- 用一个 generation/sequence 号避免旧定时器覆盖新状态。

兜底：

- 2 秒一次低频 timer，只在“候选全屏窗口存在”时启用（这是全屏策略的兜底，不是任务栏 guard）；
- 不要 60Hz/500ms 轮询。

### 6.5 反作弊约束

必须遵守：

- 不调用 `SetWindowsHookEx` 注入游戏；
- 不创建 DirectX/Vulkan overlay；
- 不修改游戏窗口样式/位置；
- 不对游戏进程 `ReadProcessMemory` / `WriteProcessMemory`；
- 不用 `CreateRemoteThread`；
- 游戏进入后，顶栏隐藏 + `ABM_REMOVE` + 非 topmost；
- 游戏期间可以暂停 `EVENT_OBJECT_LOCATIONCHANGE`，只保留 `EVENT_SYSTEM_FOREGROUND` + 2s 兜底（这是全屏策略的兜底，不是任务栏 guard），减少交互；
- `QueryFullProcessImageNameW` 只读进程名，属于普通查询；如果某些反作弊仍然敏感，可以改为只匹配窗口标题/用户名单，不打开进程。

说明：`SetWinEventHook` 是 out-of-context 系统回调，不是注入；但为了绝对保守，游戏期间尽量减少事件订阅。

### 6.6 菜单与策略联动

- 游戏进入时：
  - 关闭 flyout；
  - 隐藏顶栏；
  - 注销 AppBar；
  - 可选：暂停顶栏渲染/动画。
- 游戏退出时：
  - 恢复顶栏；
  - 重新注册 AppBar；
  - 不自动打开菜单。
- 视频进入时：
  - 保持顶栏；
  - 如果 flyout 打开，因焦点变化自动关闭即可。

### 6.7 边界情况

| 情况 | 处理 |
|---|---|
| 视频全屏但使用独占模式 | 顶栏不可见；按 `GameFullscreen` 处理或直接不干预 |
| 游戏无边框但使用 `rcWork` | 先 `ABM_REMOVE` + auto-hide，工作区变整屏，游戏铺满 |
| 游戏独占全屏 | 顶栏不可见；`ABM_REMOVE` 仍然做，保证退出后工作区正确 |
| 游戏最小化/Alt+Tab | 前台变为桌面，恢复顶栏；回游戏再隐藏 |
| 浏览器内玩网页游戏 | 若 `QUNS_RUNNING_D3D_FULL_SCREEN`，按游戏；否则按媒体 |
| 视频软件被误判为游戏 | 加入 `media` 名单；或用热键临时显示顶栏 |
| 游戏被误判为视频 | 默认未知全屏=游戏；加入 `games` 名单；热键隐藏顶栏 |

---

## 7. 任务栏 auto-hide 与工作区

### 7.1 为什么采用硬隐藏

旧方案用 `ABM_SETSTATE(ABS_AUTOHIDE)` 打开“自动隐藏任务栏”，再 `SW_HIDE`。但 auto-hide 本身就是“收起来 + 鼠标触底重新弹出”的行为：Explorer 会在屏幕底边保留触发区，鼠标一到底部就把任务栏重新 `Show` 出来，guard 再把它藏掉，表现为任务栏闪回。

当前方案（`mode=window`）：

- **运行期间清除 `ABS_AUTOHIDE`**，底边不再有“悬停唤出”触发器；退出恢复原 `ABM_GETSTATE`；
- 用 `ShowWindow(SW_HIDE)` 隐藏主/副任务栏窗口，guard 在任务栏被其他程序或 Explorer 重新显示时再隐藏；
- 非 auto-hide 的任务栏仍会占用底部工作区，因此由程序用 `SPI_SETWORKAREA` 把主屏工作区补满，顶部仍由 AppBar 预留；
- 多显示器时副屏任务栏窗口同样会被隐藏，但 `SPI_SETWORKAREA` 只作用于主屏，副屏底部保留区暂不处理。

### 7.2 启动顺序

```text
1. 单实例检查（Local\Gesktop mutex）。
2. 读取/恢复残留状态文件。
3. 快照：
   - ABM_GETSTATE（auto-hide / always-on-top 原值）
   - Shell_TrayWnd / Shell_SecondaryTrayWnd 句柄与可见性
   - 每个显示器的 rcWork / rcMonitor / DPI
4. 写状态文件（先写，再改）。
5. 清除 ABS_AUTOHIDE（记录原值，退出恢复）。
6. ShowWindow(SW_HIDE) 所有任务栏；清除 auto-hide 后 Explorer 可能把任务栏滑回，稍后再隐藏一次。
7. SPI_SETWORKAREA 把主屏工作区底部补到 rcMonitor.bottom（顶部暂不加 32）。
8. 启动 guard，等待 READY。
9. 创建壁纸窗口。
10. 创建顶栏窗口，注册 AppBar，验证 rcWork.top == 32。
```

### 7.3 运行期间：事件驱动，不轮询

guard 的主路径不再使用 500ms/2s ticker。推荐结构：

```text
guard 进程
  ├─ 隐藏的顶层窗口 "GesktopTaskbarGuard"
  │    ├─ 接收 TaskbarCreated（Explorer 重启广播）
  │    ├─ 接收 WM_APP_HIDE_TASKBAR（WinEvent 回调投递）
  │    └─ 60s WM_TIMER watchdog
  ├─ SetWinEventHook(EVENT_OBJECT_CREATE/SHOW)
  │    └─ 回调：类名匹配 -> PostMessage(WM_APP_HIDE_TASKBAR, hwnd)
  └─ 状态文件（只在句柄/状态变化时写）
```

#### 7.3.1 两个主信号

1. **`TaskbarCreated`**
   - Explorer 重启或重建任务栏时广播；
   - 这是最便宜、最可靠的“Explorer 重启”信号；
   - **必须用隐藏的顶层窗口接收**；`HWND_MESSAGE` 消息窗口收不到 `HWND_BROADCAST`；
   - 隐藏窗口用 `WS_EX_TOOLWINDOW`，不显示、不进入 Alt+Tab。

2. **`SetWinEventHook(EVENT_OBJECT_CREATE, EVENT_OBJECT_SHOW)`**
   - 监听 `Shell_TrayWnd` / `Shell_SecondaryTrayWnd` 的创建和显示；
   - 其他程序/Explorer 把任务栏 `ShowWindow(SW_SHOW)` 时，立即隐藏；
   - 使用 `WINEVENT_OUTOFCONTEXT | WINEVENT_SKIPOWNPROCESS`；
   - 这是系统事件回调，不是 `SetWindowsHookEx`，不注入 Explorer；
   - 回调只做类名过滤和 `PostMessage`，不做窗口操作。

#### 7.3.2 回调与隐藏流程

```text
taskbarCreated = RegisterWindowMessageW("TaskbarCreated")

hook = SetWinEventHook(
    EVENT_OBJECT_CREATE, EVENT_OBJECT_SHOW,
    0, callback, 0, 0,
    WINEVENT_OUTOFCONTEXT | WINEVENT_SKIPOWNPROCESS)

callback(event, hwnd, idObject, idChild):
    if idObject != OBJID_WINDOW or idChild != CHILDID_SELF:
        return
    cls = GetClassName(hwnd)
    if cls in {Shell_TrayWnd, Shell_SecondaryTrayWnd}:
        PostMessage(guardHwnd, WM_APP_HIDE_TASKBAR, hwnd, 0)

WndProc:
    if msg == taskbarCreated:
        PostMessage(WM_APP_HIDE_TASKBAR, 0, 0)

    if msg == WM_APP_HIDE_TASKBAR:
        if wParam != 0:
            hideWindow(wParam)          // 事件已给出 HWND
        else:
            hideAllTaskbars()           // TaskbarCreated/watchdog
        verifyAutoHide()
        updateStateIfChanged()

    if msg == WM_TIMER (60s):
        hideAllTaskbars()
        verifyAutoHide()
        updateStateIfChanged()
```

隐藏函数：

```text
hideWindow(hwnd):
    if hwnd == 0: return
    if not IsWindow(hwnd): return
    if not IsWindowVisible(hwnd): return   // 已经隐藏，不做无用工
    ShowWindow(hwnd, SW_HIDE)

hideAllTaskbars():
    hideWindow(FindWindowW("Shell_TrayWnd"))
    enumerate Shell_SecondaryTrayWnd and hide
```

要点：

- 事件回调已经给出 HWND，**不要每次都 `FindWindowEx` 枚举全部窗口**；
- 只有 `TaskbarCreated` / watchdog / 启动时才做全量枚举；
- `IsWindowVisible` 先判断，避免重复 `ShowWindow`；
- 状态文件只在发现新句柄或 auto-hide 状态变化时写，watchdog 不写无变化状态。

#### 7.3.3 60 秒 watchdog

- `SetTimer(guardHwnd, id, 60_000, 0)`，每分钟一次；
- 只做一次全量隐藏 + `ABM_GETSTATE` 校验；
- 覆盖“WinEvent 漏事件 / 类名变化 / Explorer 异常”的兜底；
- 60s 是性能与恢复速度的折中：1,440 次/天，CPU 几乎为零；
- 如果希望更快恢复，可改 30s（2,880 次/天）；不建议回到 2s。

#### 7.3.4 2 秒降级模式

只有在以下情况才退回 2s 轮询：

- `SetWinEventHook` 返回 0；
- 隐藏顶层窗口创建失败，收不到 `TaskbarCreated`；
- 目标 Windows 版本上事件行为异常（需记录日志）。

降级时：

- 保留 2s ticker；
- 每次 tick 调用 `hideAllTaskbars()` + `verifyAutoHide()`；
- 在日志中明确记录 `taskbar guard: event hooks unavailable, fallback to 2s polling`；
- 正常路径不应运行 2s ticker。

#### 7.3.5 为什么不用其他方式

| 方式 | 结论 |
|---|---|
| 500ms 轮询 | 2 次/秒、172,800 次/天；没必要，删除 |
| 2s 轮询作为主路径 | 0.5 次/秒、43,200 次/天；可用但浪费，降为兜底 |
| `SetWindowsHookEx(WH_SHELL)` | 全局 hook，注入 Explorer/其他进程；重且不必要 |
| `RegisterShellHookWindow` | 可作为辅助，但 Explorer 重启后注册可能丢失，需要重新注册；不如 `TaskbarCreated` + WinEvent 直接 |
| Windows 服务 | session 0 看不到用户桌面窗口；不适用 |
| 低级鼠标/键盘 hook | 完全不需要；反作弊/性能风险 |
| 每秒 `IsWindowVisible` | 纯轮询，浪费 |

#### 7.3.6 工作区不轮询

- auto-hide 模式：工作区由 Explorer 维护，**不要定时 `SPI_GETWORKAREA`/`SPI_SETWORKAREA`**；
- 只在以下时机验证/重算：
  - 启动；
  - `TaskbarCreated`；
  - 60s watchdog（只验证，不写）；
  - 游戏退出、AppBar 重新注册；
  - 显示器/DPI 变化。
- fallback `mode=spi` 时，也只在上述事件后重新应用 `SPI_SETWORKAREA`，不要每 tick 写。

#### 7.3.7 唤醒成本对比

| 方式 | 24h 唤醒次数 | 说明 |
|---|---:|---|
| 500ms 轮询 | 172,800 | 当前实现；建议删除 |
| 2s 轮询 | 43,200 | 只作为事件机制失败时的降级 |
| 30s watchdog | 2,880 | 可接受的折中 |
| 60s watchdog | 1,440 | **推荐兜底** |
| 纯事件驱动 | 0 | 最快、最省；但漏事件时无兜底 |

实际 CPU 占用都不是主要问题；主要收益是减少无意义唤醒、避免最多 2 秒的任务栏可见窗口，并且 Explorer 重启时隐藏得更快。

### 7.4 退出恢复顺序

```text
1. 停止全屏策略。
2. 关闭菜单 flyout。
3. 注销顶栏 AppBar（ABM_REMOVE），销毁顶栏窗口。
4. 恢复任务栏可见性：
   - mode=window：原可见性为 true 就 ShowWindow(SW_SHOW)，再恢复 auto-hide；
   - 旧 mode=autohide：原 auto-hide 为 true 时交给 Explorer 管理，不强制 SW_SHOW；
   - 原可见性为 false：保持隐藏。
5. ABM_SETSTATE(原 ABM_GETSTATE)。
6. 如果 mode 为 window/spi：恢复主屏 rcWork，带 SPIF_SENDCHANGE。
7. guard 删除状态文件。
```

顺序理由：

- 先注销 AppBar，释放顶部 32px；
- 再恢复任务栏状态，让 Explorer 重新计算工作区；
- 最后恢复 fallback 工作区（如果有）。

### 7.5 失败模式

| 失败 | 结果 | 恢复 |
|---|---|---|
| 主进程崩溃 | 顶栏消失；任务栏仍隐藏/auto-hide | guard 恢复 |
| guard 崩溃 | 主进程检测到，恢复并退出 | 当前逻辑 |
| 主进程 + guard 都崩溃 | 任务栏仍隐藏/auto-hide，顶栏消失 | 下次启动恢复 / `--restore` |
| Explorer 重启 | 任务栏重建；AppBar 丢失 | guard 重新隐藏；顶栏重新注册 |
| 系统重启 | 会话状态消失；auto-hide 可能持久化 | 下次启动恢复；或用户手动设置 |
| AppBar 进程崩溃 | 可能留下 32px 工作区预留 | guard 恢复工作区；Explorer 通常会在 HWND 销毁时清理 |
| `ABM_SETSTATE` 清除 auto-hide 失败 | 鼠标触底可能仍唤出任务栏 | 记录日志；窗口仍被 `SW_HIDE`，由 guard 持续压制 |
| `SPI_SETWORKAREA` 失败 | 底部仍被任务栏占用 | 记录日志；下次事件/watchdog 重试 |

`ABM_SETSTATE` 是用户设置，Explorer 可能在注销时写回注册表。  
Raymond Chen 明确警告过：程序不应把用户 auto-hide 设置当局部问题的解决办法。  
来源：<https://devblogs.microsoft.com/oldnewthing/20130801-00/?p=3643>

因此必须：

- 状态文件记录原值；
- guard 恢复；
- `--restore` 手动恢复；
- 文档明确“最坏情况是 auto-hide 设置被临时改动，用户可在设置里重新打开”。

### 7.6 工作区验证

硬隐藏后，任务栏窗口不可见但 Explorer 仍可能占用主屏工作区。启动时必须验证：

```text
GetMonitorInfo(monitor).rcWork.bottom == rcMonitor.bottom
```

如果不是，由程序用 `SPI_SETWORKAREA` 把主屏 `rcWork` 设为 `[0, 0, W, H]`（顶部 AppBar 注册后再设为 `[0, 32, W, H]`），不广播 `WM_SETTINGCHANGE`，避免 Explorer 重新预留。

- Explorer 仍可能在某些事件后重新预留底部；guard 在 `TaskbarCreated`、WinEvent、60s watchdog 时重新校验并补满。
- 已有最大化窗口可能不会立即变大，需要重新调整窗口或等 Explorer 刷新。
- 该路径现在是主路径，不再是 auto-hide 不可用时的兜底。

### 7.7 状态文件建议

```json
{
  "version": 2,
  "ownerPid": 12345,
  "createdAt": "2026-11-30T...",
  "mode": "window",            // "window" | "autohide" | "spi" | "legacy"
  "autoHideState": 0,          // ABM_GETSTATE 原值
  "taskbar": {
    "primary": { "handle": 131336, "visible": true },
    "secondary": []
  },
  "snapUI": {
    "enableSnapBar":          { "exists": false, "value": 0 },
    "enableSnapAssistFlyout": { "exists": false, "value": 0 }
  },
  "workAreas": [
    {
      "device": "\\\\.\\DISPLAY1",
      "rcWork":    { "left": 0, "top": 0, "right": 1707, "bottom": 1019 },
      "rcMonitor": { "left": 0, "top": 0, "right": 1707, "bottom": 1067 },
      "dpi": 108
    }
  ]
}
```

- 写入时机：**任何修改之前**先写快照；发现新任务栏句柄后更新 `taskbar`；退出前不删，由 guard 删。
- 损坏/缺失：fail-safe，先 `SW_SHOW` 任务栏、恢复 `rcWork` 到 `rcMonitor`/上次已知值，再退出。
- 单实例锁：`Local\Gesktop`；第二个实例只做 `--restore` 或提示已运行。
- `--restore` 模式：不创建窗口，只读状态文件恢复任务栏/工作区/auto-hide，然后退出。用于用户手动救援。

---

## 8. 菜单与玻璃渲染

### 8.1 为什么不能用当前 PopoverMenu

`internal/ui/components/menu_button.go` 的 `GlassMenuButton` 最终调用 `trigger.PopoverMenuButton`，MyGo 的 popover 是 `ui.Overlay`，绘制在**同一个窗口**里。  
顶栏窗口只有 32px 高，菜单会被窗口客户区裁剪，无法向下展开。

### 8.2 用独立 Flyout

推荐：

```go
flyout := mygo.NewFlyout(mygo.FlyoutOptions{
    Parent:    barWindow,
    Anchor:    buttonBounds,       // 相对顶栏内容区
    Placement: mygo.PlacementBottomStart,
    Gap:       4,
    Width:     260,
    Height:    220,
    Focusable: true,               // 菜单需要键盘/Esc/IME
    Shadow:    true,
    Content:   ui.View(desktopui.MenuRoot),
})
```

要点：

- Flyout 是独立顶层窗口，不受 32px 顶栏裁剪；
- `Focusable: true` 让它取得键盘、处理 Esc、点击外部关闭；
- `Parent: barWindow` 让它跟随顶栏、始终在顶栏之上；
- `PlacementBottomStart` 从按钮下方展开；
- `FitContent` 可选，但菜单项多时建议固定宽高 + 滚动。

需要验证：

- 非激活顶栏点击后，flyout 能否 `SetForegroundWindow` / 取得键盘；
- 如果不行，顶栏改为可聚焦（像任务栏），或使用 native menu；
- flyout 是否在顶栏 topmost 之上；如果不在，可能需要给 MyGo 加 `FlyoutOptions.AlwaysOnTop`，或用 `NewWindow` + `Parent` + `AlwaysOnTop`。

### 8.3 玻璃材质

当前 `GlassSurface` 采样的是**窗口内已绘制的像素**。拆窗后：

- 顶栏窗口：先绘制壁纸顶部 32px，再画玻璃；
- 菜单 flyout：透明窗口，玻璃采样不到下面的壁纸；两个选择：
  1. `Vibrancy`（Windows 11 22H2+）让 DWM 在 flyout 后面做模糊；但自定义 `surfaceMaterial` 的采样逻辑不一定能读到 DWM 背景，需要实测；
  2. 给 flyout 绘制一块壁纸裁剪/不透明面板，再画玻璃；视觉最可控，但需要计算 flyout 屏幕矩形对应的壁纸区域。

建议：

- 顶栏：画壁纸顶部裁剪；
- 菜单：先用不透明/半透明面板 + `glass.Clear`，保证可读性；后续再优化成壁纸裁剪或 Vibrancy。

### 8.4 Genie 动画

`internal/ui/components/genie.go` 的吸入动画依赖窗口内 overlay 的布局/裁剪，不能直接复用到独立 flyout。

建议：

- 第一阶段删掉 Genie 动画，用简单 fade/无动画；
- 后续如需动画，动画 flyout 的 opacity 或位置，不要每帧改窗口大小；
- 不要为了动画牺牲性能。

### 8.5 键盘 / IME / 辅助功能

- 顶栏本身 `DisableFocus`，不接收键盘；
- 菜单 flyout `Focusable`，接收键盘/Esc/方向键/IME；
- 如果未来顶栏要加搜索框/输入框，必须用可聚焦 flyout/窗口，不能放在非激活顶栏里；
- 菜单项要有 UIA 名称/角色；测试 Narrator；
- 非激活顶栏可能不被屏幕阅读器聚焦，但菜单 flyout 可以。

---

## 9. MyGo fork / 上游

### 9.1 保留的部分

当前 fork 的以下改动仍然需要：

- `WindowOptions.DisableFocus` → `platformOptions.Focusable`；
- Windows `WS_EX_NOACTIVATE`；
- `WM_MOUSEACTIVATE` 返回 `MA_NOACTIVATE`；
- `Show()` 使用 `SW_SHOWNOACTIVATE`，不调用 `SetForegroundWindow`；
- `Focus()/Blur()` no-op；
- `surface.go` / `pointer.go` 非 focusable 不 `SetFocus`；
- `app.go` `Activate()` 跳过非 focusable；
- `menu.go` 非 focusable 不接管菜单键盘（对顶栏内菜单有意义；flyout 不受影响）。

### 9.2 需要新增/补齐

1. **`WS_EX_TOOLWINDOW` 公开选项**
   - 顶栏用 `Panel` 已经有了；
   - 壁纸窗口如果出现在 Alt+Tab，需要 `ToolWindow` 选项或 fork 补样式；
   - `SkipTaskbar` 只删任务栏按钮，不保证 Alt+Tab 不出现。

2. **`OnNativeMessage` 或子类化**
   - AppBar 回调需要；
   - 先用 `SetWindowSubclass`，不阻塞 upstream；
   - 后续可给 MyGo 加公开消息 hook。

3. **Bottom-most / desktop layer 选项**
   - 当前 `lowerToDesktopLayer` 只下沉一次；
   - Win+D、其他 z-order 变化可能把壁纸窗口抬起来；
   - 上游 owner 在 #2556 明确说 `DisableFocus` 不解决“保持在最底层”，需要单独的 window level 选项；
   - 短期：在 Gesktop 侧处理 `WM_WINDOWPOSCHANGING`，强制 `HWND_BOTTOM`；
   - 长期：upstream 增加 `WindowLevel` / `BottomMost`。

4. **Flyout topmost / foreground**
   - 如果 `NewFlyout` 在 topmost 顶栏上不能取得前台/键盘，给 `FlyoutOptions` 加 `AlwaysOnTop`，或改用 `NewWindow` + `Parent` + `AlwaysOnTop`。

### 9.3 上游状态

- issue #2556 仍 open；
- owner 认为 `DisableFocus` 合理，主要是 plumbing，但还没有 PR/合并；
- 不要现在删除 `third_party/mygo`；
- 即使 upstream 合并 `DisableFocus`，仍需要 bottom-most / desktop layer 方案；
- fork 可能缩小，但不会因为 Shell 替换/AppBar 而完全消失。

### 9.4 Shell 替换为什么不能消除 fork

- Shell 替换去掉的是任务栏/守卫，不是“点击桌面不抢焦点”的需求；
- Gesktop 变成 Shell 后，桌面窗口仍是普通窗口；点击它仍会激活/置前，除非继续用 `WS_EX_NOACTIVATE`；
- 菜单/键盘仍需要可聚焦窗口；
- 非激活桌面 + 可聚焦菜单的组合仍然存在；
- 唯一能完全去掉 fork 的路径是：壁纸变成 WorkerW 子窗口（不接收输入）+ 顶栏变成普通可聚焦窗口（像任务栏）+ 菜单用普通 flyout；但这会失去 Gesktop 对桌面区域的交互。

---

## 10. 代码结构建议

```text
cmd/gesktop/main.go                 // 单实例、启动顺序、退出顺序、--restore/--safe-mode
internal/desktop/
    wallpaper_window.go             // NewWallpaperWindow
    bar_window.go                   // NewBarWindow，Panel+DisableFocus
    bar_appbar_windows.go           // ABM_NEW/QUERYPOS/SETPOS/REMOVE + 子类化回调
    bar_policy_windows.go           // 全屏策略状态机
    foreground_watch_windows.go     // SetWinEventHook + SHQueryUserNotificationState
    bottom_most_windows.go          // HWND_BOTTOM / WM_WINDOWPOSCHANGING
    dpi.go                          // DIP->px、per-monitor DPI
internal/taskbar/
    manager_windows.go              // 可见性 + ABM_GETSTATE/SETSTATE
    workarea_windows.go             // fallback SPI snapshot/restore
    guard.go                        // 事件驱动 + 60s watchdog（2s 仅降级）
    state.go                        // v2 schema
    restore_cmd_windows.go          // --restore
internal/ui/
    wallpaper_root.go               // 只画壁纸
    bar_root.go                     // 32px 顶栏
    menu_root.go                    // flyout 菜单内容
    components/glass.go             // 壁纸裁剪/玻璃
    components/menu_button.go       // 保留给其他场景；顶栏不用
```

建议的函数/接口：

```go
type Controller struct { ... }

func StartController(stateFile string, opts Options) (*Controller, error)
func (c *Controller) Restore() error
func (c *Controller) CleanupState() error

type Snapshot struct {
    Version   int
    OwnerPID  int
    Mode      string        // "autohide" | "spi"
    AutoHide  uint32        // ABM_GETSTATE 原值
    Taskbar   TaskbarState
    WorkAreas []MonitorWorkArea
}
func SnapshotState() (Snapshot, error)
func ApplyAutoHide(s Snapshot) error
func RestoreState(s Snapshot) error

func NewBarWindow(mon Monitor) (*mygo.Window, error)
func RegisterAppBar(hwnd uintptr, heightPx int) error
func UnregisterAppBar(hwnd uintptr) error

type Policy int
const (
    PolicyNormal Policy = iota
    PolicyMediaFullscreen
    PolicyGameFullscreen
)
func EvaluateForeground() Policy
func ApplyPolicy(p Policy) error
```

`main.go` 生命周期：

```text
main:
  if --taskbar-guard: RunGuard
  if --restore: RestoreOnly
  if --safe-mode: no taskbar changes, no AppBar
  single instance lock
  controller = StartController(...)
  wallpaper = NewWallpaperWindow(...)
  bar = NewBarWindow(...)
  RegisterAppBar(bar)
  policy = StartPolicyEngine(bar)
  App.Run()
  policy.Stop()
  UnregisterAppBar(bar)
  controller.Restore()
```

---

## 11. 生命周期与恢复

### 11.1 正常退出

1. 停止策略引擎；
2. 关闭 flyout；
3. `ABM_REMOVE` 顶栏；
4. 恢复任务栏可见性/auto-hide；
5. 恢复 fallback 工作区（如果 mode=spi）；
6. guard 删除状态文件；
7. 退出。

### 11.2 主进程崩溃

- 顶栏随主进程销毁；
- guard 检测主进程退出；
- guard：
  - `ShowWindow(SW_SHOW)` 原可见任务栏；
  - `ABM_SETSTATE(原值)`；
  - 恢复 `rcWork` 快照（如果 mode=spi）；
  - 删除状态文件。
- AppBar：Explorer 通常在 HWND 销毁时清理；guard 恢复工作区兜底。

### 11.3 guard 崩溃

- 主进程检测 `cmd.Wait()` 退出；
- 主进程恢复并 `App.Quit()`；
- 当前逻辑保留，但恢复动作要加上 auto-hide/工作区。

### 11.4 两者都被强杀

- 状态文件残留；
- 下次启动：
  - `RecoverStaleState` 先恢复任务栏/auto-hide/工作区；
  - 再启动新实例。
- 用户可运行 `gesktop.exe --restore` 手动恢复；
- 如果用户不再启动 Gesktop：
  - auto-hide 可能残留；
  - `--restore` 或 Windows 设置手动关闭；
  - 这是 auto-hide 方案的最坏情况，文档必须写明。

### 11.5 Explorer 重启

- guard 监听 `TaskbarCreated`；
- 新任务栏：
  - 隐藏；
  - 检查/恢复 auto-hide；
  - 更新状态文件句柄；
- 顶栏：
  - 如果不是游戏状态，重新 `ABM_NEW` / `SETPOS`；
  - 如果是游戏状态，保持隐藏/注销，等游戏退出再注册；
- 工作区：
  - auto-hide 模式：Explorer 自动重算；
  - spi 模式：重新应用 `SPI_SETWORKAREA`。

### 11.6 系统重启

- 窗口/AppBar 消失；
- auto-hide 可能持久化；
- 下次启动读状态文件恢复；
- 如果用户不再启动，手动设置。

### 11.7 Shell 替换（本方案不做，仅附录）

如果未来做 Shell 替换：

- 改 Shell/策略后必须注销/登录；
- 恢复：改回 `explorer.exe` + 注销/登录；
- 失败：`Ctrl+Alt+Del` → 任务管理器 → `explorer.exe` / `regedit`；
- 专用测试账户/VM；
- 不在日用账户改 HKLM。

---

## 12. 性能预算

| 项目 | 目标 | 说明 |
|---|---|---|
| 任务栏监听 | `TaskbarCreated` + WinEvent + 60s watchdog | 不再 500ms/2s 轮询；2s 仅事件机制失败时降级 |
| 全屏检测 | 前台变化 + 300ms 防抖 + 2s 兜底 | 2s 只在“候选全屏窗口存在”时启用；不每帧查询 |
| AppBar | 只发消息 | 启动/退出/位置变化/游戏切换 |
| 工作区 | 一次性 | auto-hide 由 Explorer 维护；fallback 只在事件后写 |
| 顶栏绘制 | 32px 小 surface | 菜单/主题/壁纸变化才重绘 |
| 菜单 | 独立 flyout | 打开时创建/复用；不要每帧改窗口大小 |
| 游戏 | 零 overlay | 顶栏隐藏、AppBar 注销、非 topmost |
| 透明 | 只顶栏/菜单小面积 | 不做全屏透明 |
| 内存 | 两个小窗口 + flyout | 比单窗口多一个 surface，可接受 |

---

## 13. 测试矩阵

### 13.1 功能

| 编号 | 场景 | 预期 |
|---|---|---|
| F1 | 普通窗口打开 | 顶栏可见，任务栏隐藏 |
| F2 | 最大化 Notepad/Explorer | 顶栏可见，窗口从 y=32 开始，底部到屏幕底 |
| F3 | 浏览器 F11 视频全屏 | 顶栏可见；视频使用 rcWork 时从 32 开始；使用 rcMonitor 时顶栏覆盖顶部 32px |
| F4 | VLC/PotPlayer 全屏 | 顶栏可见 |
| F5 | 已知游戏无边框全屏 | 顶栏隐藏，AppBar 注销，`rcWork == rcMonitor`，游戏铺满 |
| F6 | 独占全屏游戏 | 顶栏不可见；退出后恢复 |
| F7 | Alt+Tab 游戏↔桌面 | 防抖，无闪烁；桌面时顶栏恢复 |
| F8 | 视频全屏时打开菜单 | flyout 在顶栏下方，不被裁剪 |
| F9 | 菜单键盘/Esc/IME | 正常 |
| F10 | 顶栏不抢焦点 | 点击顶栏，当前应用不被抢前台 |

### 13.2 恢复

| 编号 | 场景 | 预期 |
|---|---|---|
| R1 | 正常退出 | 任务栏恢复，auto-hide 恢复，工作区恢复 |
| R2 | 强杀主进程 | guard 恢复 |
| R3 | 强杀 guard | 主进程恢复并退出 |
| R4 | 同时强杀主进程+guard | 下次启动/`--restore` 恢复 |
| R5 | Explorer 重启 | 任务栏重新隐藏，auto-hide 保持，AppBar 重注册 |
| R6 | 系统重启 | 下次启动恢复；auto-hide 残留可手动/`--restore` |
| R7 | 状态文件损坏 | fail-safe：恢复任务栏，退出 |
| R8 | 游戏崩溃 | 前台变化后恢复顶栏/AppBar |
| R9 | 其他程序 `ShowWindow(SW_SHOW)` 任务栏 | WinEvent `EVENT_OBJECT_SHOW` 立即隐藏 |
| R10 | 模拟 Explorer 重启/`TaskbarCreated` | 不依赖 2s ticker，立即重新隐藏 |
| R11 | 模拟 `SetWinEventHook` 失败 | 日志记录降级，2s 轮询仍能隐藏 |

### 13.3 多显示器 / DPI

| 编号 | 场景 | 预期 |
|---|---|---|
| D1 | 双屏，任务栏在所有屏 | 所有任务栏隐藏，工作区全屏 |
| D2 | 顶栏只主屏 | 主屏 rcWork.top=32，副屏 rcWork.top=0 |
| D3 | 125%/150% 缩放 | 顶栏高度/工作区物理像素正确 |
| D4 | 游戏在主屏，副屏桌面 | 主屏顶栏隐藏，副屏顶栏保留（如果实现） |
| D5 | 游戏切换显示器 | 重新计算，不闪 |

### 13.4 反作弊 / 性能

| 编号 | 场景 | 预期 |
|---|---|---|
| A1 | 已知反作弊游戏 | 顶栏隐藏，无注入，无 hook，游戏正常 |
| A2 | 游戏内 Alt+Tab | 顶栏不闪现 |
| A3 | 视频全屏 2 小时 | 顶栏稳定，无内存增长 |
| A4 | 空闲 8 小时 | CPU 接近 0，guard 定时唤醒约 480 次（60s watchdog） |
| A5 | 游戏帧时间对比 | 顶栏隐藏时与无 Gesktop 基本一致 |
| A6 | 任务栏事件风暴（反复显示/隐藏） | 事件回调防抖/去重，不出现闪烁或 CPU 峰值 |

---

## 14. 实施顺序

### M0：技术验证（1–2 天）

1. 在 26H2 上验证 `ABM_SETSTATE(ABS_AUTOHIDE)` + `SW_HIDE` 后 `rcWork.bottom == rcMonitor.bottom`；
2. 验证顶部 AppBar 32px 后 `rcWork.top == 32`；
3. 验证 `ABM_REMOVE` 后 `rcWork` 恢复全屏；
4. 验证 Explorer 重启后行为；
5. 验证 `SHQueryUserNotificationState` 对视频/游戏/无边框游戏的返回值；
6. 验证 topmost 32px 窗口在 Chrome F11/VLC 全屏上的可见性；
7. 验证 MyGo `Panel + DisableFocus` 顶栏 + `NewFlyout` 的焦点/键盘；
8. 验证 26H2 上 `TaskbarCreated` + `SetWinEventHook` 能捕获 Explorer 重启/任务栏重新显示，并确认 60s watchdog 与 2s 降级路径。

### M1：拆窗口

- 拆 `Root` 为 `WallpaperRoot` + `BarRoot`；
- 新建顶栏窗口；
- 菜单改 flyout；
- 壁纸裁剪 + 玻璃；
- 保持当前任务栏隐藏，先不改工作区。

### M2：任务栏 auto-hide + 恢复

- `ABM_GETSTATE` / `ABM_SETSTATE`；
- 状态文件 v2；
- guard 改为事件驱动：`TaskbarCreated` + `SetWinEventHook` + 60s watchdog；
- 2s 轮询仅作为事件机制失败时的降级；
- guard 恢复；
- `--restore`；
- Explorer 重启；
- 验证底部填满。

### M3：全屏策略

- `SetWinEventHook`；
- `SHQueryUserNotificationState`；
- 进程名单；
- Game/Media/Normal 状态机；
- 游戏 `ABM_REMOVE` + 隐藏；
- 视频保留；
- 防抖/异常恢复。

### M4：多显示器 / DPI / 性能

- per-monitor 顶栏；
- DPI；
- 事件驱动 guard；
- 性能测试；
- 反作弊测试。

### M5：MyGo upstream

- `DisableFocus` PR；
- `OnNativeMessage`；
- bottom-most / window level；
- 删除 fork 的时机。

---

## 15. 风险与回退

| 风险 | 影响 | 回退 |
|---|---|---|
| `ABM_SETSTATE` 在 26H2 无效 | 底部仍 48px | 回退 `SPI_SETWORKAREA` 会话级 |
| Explorer 重启后 auto-hide 被重置 | 任务栏出现/工作区变化 | guard 重新设置 |
| WinEvent 漏事件/类名变化 | 任务栏可能短暂或长期可见 | 60s watchdog 兜底；必要时 2s 降级 |
| `SetWinEventHook` 安装失败 | 事件路径不可用 | 日志 warning，降级 2s 轮询 |
| 隐藏窗口收不到 `TaskbarCreated` | Explorer 重启后延迟恢复 | WinEvent create 兜底 + 60s watchdog |
| AppBar 契约偏离导致视频 z-order 冲突 | 顶栏被覆盖/视频异常 | 配置 `alwaysYieldOnFullscreen` |
| 游戏误判为视频 | 顶栏覆盖游戏 | 默认 unknown=game；用户名单；热键隐藏顶栏 |
| 视频误判为游戏 | 顶栏消失 | 媒体名单；用户 `media` 列表 |
| AppBar 残留 32px | 游戏顶部空隙 | 游戏进入 `ABM_REMOVE`；guard 恢复工作区 |
| `SetWindowSubclass` 不稳定 | 顶栏消息丢失 | 改 MyGo `OnNativeMessage` |
| flyout 抢不到前台 | 菜单键盘失效 | 顶栏可聚焦 / native menu |
| auto-hide 残留 | 用户任务栏消失 | `--restore` / 设置手动恢复 |
| 反作弊误判 | 游戏异常 | 不注入、不 hook、游戏时完全隐藏；必要时改为只做壁纸 |

---

## 16. 待确认问题

1. **未知全屏应用默认隐藏还是保留顶栏？**
   - 建议：默认隐藏（`unknownFullscreen: "game"`），保护反作弊；视频用户可加入 `media` 名单。
2. **视频全屏时，顶栏覆盖顶部 32px 是否可接受？**
   - 建议：可接受；如果不可接受，提供 `mediaTopBar: "autoHide"`。
3. **多显示器顶栏：只主屏还是每屏都有？**
   - 建议：第一阶段只主屏；工作区处理所有显示器；后续再扩展。
4. **是否接受 auto-hide 残留的最坏情况？**
   - 建议：接受，并提供 `--restore` + 下次启动恢复；如果不可接受，改用 `SPI_SETWORKAREA` 会话级。
5. **是否需要顶栏全局热键（如 `Ctrl+Alt+B` 切换显示）？**
   - 建议：需要，作为误判/临时全屏的逃生口；不注册退出热键。
6. **是否需要 `--safe-mode`？**
   - 建议：需要；不隐藏任务栏、不注册 AppBar，仅壁纸+topmost 顶栏，用于排查问题。

---

## 17. 参考与证据等级

**A：微软官方文档/官方博客**

- AppBar 概述与消息：<https://learn.microsoft.com/en-us/windows/win32/shell/application-desktop-toolbars>
- `ABN_FULLSCREENAPP`（AppBar 必须让位）：<https://learn.microsoft.com/en-us/windows/win32/shell/abn-fullscreenapp>
- `ABM_SETSTATE`：<https://learn.microsoft.com/en-us/windows/win32/shell/abm-setstate>
- `SystemParametersInfo`（`SPI_SETWORKAREA` / `SPI_GETWORKAREA`）：<https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-systemparametersinfow>
- `SHQueryUserNotificationState`：<https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shqueryusernotificationstate>
- `SetWinEventHook`：<https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwineventhook>
- Shell Launcher：<https://learn.microsoft.com/en-us/windows/configuration/shell-launcher/>
- Shell Launcher 配置/退出动作：<https://learn.microsoft.com/en-us/windows/configuration/shell-launcher/configure>
- Assigned Access：<https://learn.microsoft.com/en-us/windows/configuration/assigned-access/>
- Custom User Interface 策略：<https://learn.microsoft.com/en-us/previous-versions/cc959176(v=technet.10)>
- 不同用户不同 Shell（XP Embedded，归档）：<https://learn.microsoft.com/en-us/previous-versions/windows/embedded/ms838576(v=winembedded.5)>
- DirectX Fullscreen Optimizations：<https://devblogs.microsoft.com/directx/demystifying-full-screen-optimizations/>
- Raymond Chen：`ABM_SETSTATE` 是用户设置：<https://devblogs.microsoft.com/oldnewthing/20130801-00/?p=3643>

**B：微软员工/维护者转述、开源实现、上游维护者评论**

- Lively 转述微软关于 Windows 11 raised desktop 的说明：<https://github.com/lively-community/lively/issues/2074#issuecomment-2030571469>
- Lively `WinDesktopCore.cs`（WorkerW / Progman / 0x052C / SetParent / TaskbarCreated）：<https://github.com/rocksdanister/lively/blob/master/src/Lively/Lively/Core/WinDesktopCore.cs>
- MyGo issue #2556（`DisableFocus`、desktop layer 的讨论）：<https://github.com/egoist/mygo/issues/2556>

**C：社区实测/逆向/StackOverflow/本机实测**

- 本机工作区测量：`Bounds=1707x1067`，`WorkingArea=1707x1019`，`ABM_GETSTATE=0`。
- 本机系统识别：`Win32_OperatingSystem.Caption = Microsoft Windows 11 家庭版 中文版`，`BuildNumber=26300`，`DisplayVersion=26H2`；`ProductName` 仍为 `Windows 10 Home China`（兼容字符串）。
- AppBar 无 Explorer 不预留空间：<https://stackoverflow.com/questions/44357780/is-there-a-way-to-use-appbar-without-having-explorer-exe-process-running>
- 进程被杀后 AppBar 清理问题（历史）：<https://stackoverflow.com/questions/307643>
- Windows 11 `ABM_SETSTATE` 回归（22621）：<https://learn.microsoft.com/en-us/answers/questions/1230347/hidden-taskbar-function-is-out-of-work-by-using-sh>
- per-monitor-taskbar（`SPI_SETWORKAREA` 会话级、无广播、崩溃恢复的实践）：<https://github.com/nikoleinonen/per-monitor-taskbar>
- `SPI_SETWORKAREA` 增大工作区时已有最大化窗口可能不重排：<https://www.autoitscript.com/forum/topic/159545-spi_setworkarea-updates-windows-if-reduced-but-not-increased>
- Wallpaper Engine 官方帮助（不替换系统文件、Application Rules）：<https://help.wallpaperengine.io/en/crash/system.html>、<https://help.wallpaperengine.io/en/functionality/applicationrules.html>

---

## 18. 结论

- **是的，可以继续以“全屏 app”作为壁纸层，但不要继续单窗口全屏 app。**
- **顶栏必须拆成独立 topmost 窗口，并注册为顶部 AppBar**；这是“平时始终保留”的基础。
- **视频全屏保留顶栏，游戏全屏隐藏顶栏并注销 AppBar**；这是“视频尽量保留、游戏完全让出屏幕、避免反作弊误判”的实现方式。
- **底部用任务栏 auto-hide + 隐藏窗口**，由 Explorer 维护工作区；退出/崩溃恢复原 `ABM_GETSTATE` 和任务栏可见性。
- **不做 Shell 替换**；它不能解决独占全屏顶栏问题，反而带来巨大的功能/开发/恢复成本。
- **MyGo fork 不能现在删除**；`DisableFocus` 仍是核心能力，上游 #2556 仍 open；bottom-most / 消息 hook 还需要补。
- **26H2 是本项目的最新验证基线**；所有 22H2/24H2 的结论只能作为参考，必须在 26H2 上做 M0 实测。
