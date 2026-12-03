# Gesktop 项目全局信息

本文档只记录**项目级、稳定、跨会话**需要的信息，帮助后续会话快速接手。
不记录当前会话进度、临时命令、调试过程或可直接从代码读出的实现细节。

## 项目目标

Gesktop 以 Windows 桌面层应用的形式实现自定义桌面：

- 使用 Go 和 `github.com/egoist/mygo`；
- 使用 MyGo Native UI；
- 不使用 WebView；
- 资源占用尽可能低；
- 壁纸窗口全屏、无边框、无系统标题栏，沉在普通窗口之下；
- 顶栏是独立的 32 DIP 窗口，普通/最大化窗口下始终可见；
- 视频全屏尽量保留顶栏；游戏全屏隐藏顶栏并让出整个显示器；
- Windows 任务栏在 Gesktop 运行期间隐藏，退出后恢复原状。

## 技术边界

- Go 模块：`gesktop`；
- Go 版本：由 `go.mod` 决定，当前 MyGo v0.10.0 要求 Go 1.27.3 以上；
- 当前平台优先级：Windows；
- 顶栏 WiFi/蓝牙开关使用 `github.com/deploymenttheory/go-bindings-winrt` 的 Radio 绑定，只在用户点击时调用；
- UI：`Content: ui.View(...)`；
- 禁止使用 `URL`、`Page`、`ui.WebView`；
- 发布时可考虑 `-tags=mygo_nowebview`。

## 已确认的全局架构决策

### 窗口分层

- **壁纸窗口**：`WallpaperRoot`，全屏、无边框、`DisableFocus`、不置顶；
  - 先隐藏创建，添加 `WS_EX_TOOLWINDOW` 后显示，避免出现在 Alt+Tab；
  - 使用 `WM_WINDOWPOSCHANGED` 子类化持续沉到普通窗口之下；
- **顶栏窗口**：`BarRoot`，32 DIP、`Panel + DisableFocus + AlwaysOnTop`；
  - 注册为 `ABE_TOP` AppBar，为 Explorer 预留顶部 32px；
  - 只绘制壁纸顶部裁剪和液态玻璃，不承载完整桌面内容；
- **菜单 flyout**：独立 `mygo.NewFlyout`，`Focusable: true`；
  - 不再使用顶栏窗口内的 `PopoverMenuButton`；
  - 固定在顶栏按钮下方展开，支持键盘、Esc 和点击外部关闭；
  - 打开前截取 flyout 屏幕区域，玻璃直接采样实际被压在下面的应用；截取失败时才回退到壁纸裁剪；
  - 菜单高度由菜单项数量和固定内边距计算，不保留多余空白；
  - 菜单打开期间以 20ms 短轮询检测菜单外鼠标按下，点击任何菜单外位置都会关闭，不依赖焦点变化；
  - flyout 关闭系统阴影、DWM 边框和 DWM 圆角偏好（`DWMWCP_DONOTROUND`），只保留 Genie 玻璃自身的 rim；`DWMWCP_ROUND` 会让 DWM 给整个窗口矩形投一层阴影，而 Genie 只收缩面板内容，动画中会留下静止的灰色阴影外框；面板圆角由玻璃 `Radius` 自绘；
  - 菜单项关闭和 Esc 会先播放 Genie 吸入动画，动画结束后才销毁 flyout 窗口。

### 任务栏策略

采用**可逆隐藏**，不是 Shell Launcher，也不是 Assigned Access：

- 保留 Explorer；
- 不修改注册表任务栏设置；
- 不重启或杀死 explorer.exe；
- 不替换系统 Shell；
- `ABM_SETSTATE(ABS_AUTOHIDE)` + `ShowWindow(SW_HIDE)`；
- 退出时恢复启动前的 `ABM_GETSTATE`、任务栏可见性和工作区；
- auto-hide 不可用时回退 `mode=spi`，由程序写主屏工作区；
- 接受“auto-hide 可能残留”的最坏情况，提供 `--restore` 手动救援。

### Guard 进程

任务栏隐藏由独立 guard 保证可恢复：

- 同一可执行文件通过 `--taskbar-guard` 进入 guard 模式；
- guard 快照任务栏窗口、auto-hide、所有显示器工作区和 DPI；
- 状态文件为 `taskbar-guard.json`，版本 2，兼容读取版本 1；
- guard 同时快照并关闭 Windows 原生 Snap Layouts 顶部拖拽布局条和最大化按钮布局浮层（`EnableSnapBar`、`EnableSnapAssistFlyout`），退出恢复原值；
- 主路径使用 `TaskbarCreated` + `SetWinEventHook` + 60s watchdog；
- 2s 轮询只在事件机制不可用时降级；
- 主进程异常退出时由 guard 恢复；
- guard 不可用时主进程不允许继续隐藏任务栏；
- 状态文件损坏时执行 fail-safe：显示任务栏、恢复主屏工作区并退出。

### 全屏策略

- `Normal`：顶栏显示，AppBar 注册，topmost；
- `MediaFullscreen`：默认保留顶栏；可配置 `mediaTopBar=autoHide`；
- `GameFullscreen`：关闭 flyout、隐藏顶栏、取消 topmost、`ABM_REMOVE`；
- 判定使用前台窗口、显示器覆盖、`SHQueryUserNotificationState`、进程名单和窗口样式；
- 事件驱动 + 300ms 防抖；进入游戏 150ms 执行，退出游戏 500ms 恢复；
- 2s 兜底 timer 只在候选全屏存在或事件 hook 不可用时启用；
- 配置位于用户数据目录 `fullscreen-policy.json`；
- `Ctrl+Alt+B` 临时切换顶栏显示，作为误判逃生口。

### 主窗口策略

- 壁纸窗口：`Frameless`、`FullScreen`、`Hidden`、`SkipTaskbar`、`DisableFocus`；
- 顶栏窗口：`Panel`、`Hidden`、`DisableFocus`、`AlwaysOnTop`、32 DIP；
- 顶栏窗口先用 `FullScreen` 创建再退出：Windows 会按创建时的 caption 样式缓存最小窗口高度（150% DPI 下为 56px），只靠 `SetWindowPos` 无法保持 32 DIP（48px）；
- 顶栏窗口必须覆盖 MyGo Panel 默认的 DWM 圆角（`DWMWCP_DONOTROUND`），否则 DWM 会把四个角都裁圆；玻璃表面只负责下方两个圆角；
- 不设置 `StateKey`；
- 不使用透明全屏窗口；
- 不使用 `OnLeaveFullScreen` 强制抢回前台。

### NVIDIA overlay profile（当前手动阶段）

当前阶段程序始终以桌面层窗口运行；NVIDIA overlay 由本地手动写入的 per-app profile 关闭，不在程序启动阶段修改 NVIDIA 配置。

- profile 名：`Gesktop`；
- 应用名：`gesktop.exe`；
- 设置：`0x809D5F60 = 0x10000000`（仅对该程序关闭 NVIDIA App overlay）；
- 需要管理员权限；可用 NVAPI DRS 写入，或在 NVIDIA Profile Inspector 中创建同名 profile 并添加该 exe 后设置上述值；
- profile 写入后，NVIDIA App 不再把 Gesktop 识别为运行中的游戏，菜单反复打开也不会再出现 “按 Alt+Z” 提示；
- 驱动更新可能重置 profile；未应用 profile 时 NVIDIA 仍可能误判，需要重新应用。

安装器加入后，由安装器在管理员上下文中写入同一个 profile；程序启动阶段不做 NVIDIA 配置修改。详细手动步骤见 `docs/NVIDIA_OVERLAY_PROFILE.md`。

## 目录职责

```text
cmd/gesktop              程序入口；单实例、启动/退出顺序、--restore、--safe-mode、guard 模式
cmd/m0probe              Windows 原生行为探针（AppBar、工作区、全屏状态）
cmd/m0probe-bar          MyGo 顶栏 + flyout 焦点探针
cmd/notifyprobe          通知探针（拉取/监听/删除/清空/跳转/横幅抑制与还原）
internal/taskbar         任务栏快照、auto-hide、工作区 fallback、guard、状态文件和恢复
internal/desktop         壁纸窗口、顶栏窗口、AppBar、全屏策略、菜单 flyout、右上角通知卡片、显示器/DPI
internal/ui              WallpaperRoot / BarRoot / MenuRoot、快捷设置/通知/WiFi/蓝牙/音量面板和玻璃组件
internal/ui/assets       状态栏、网络、音量、电池和菜单图标 SVG 资源
internal/sysinfo         性能指标采样与事件驱动的音量/电池/网络状态
internal/notify          系统通知中心监听快照、单条删除/清空、新增通知广播
internal/system          系统设置页打开、AUMID 应用启动、通知横幅抑制与还原
internal/netinfo         当前网络类型、WiFi 状态/扫描/连接
internal/bluetooth       蓝牙开关、已配对设备
internal/radio           WinRT Radio 开关封装（WiFi/蓝牙）
internal/ime             输入法中英文状态与切换
internal/logging         主进程与 guard 共用的文件日志
internal/wallpaper       系统壁纸读取、解码和绘制快照
resources/icon.png       应用图标，由 menu-black.svg 栅格化得到
mygo.json                MyGo 构建配置（入口、应用名、图标）
docs/PROJECT_CONTEXT.md  本文件，项目全局信息
docs/WINDOWS_DESKTOP_INTEGRATION.md  Windows 桌面集成设计与实现状态
docs/NVIDIA_OVERLAY_PROFILE.md  NVIDIA overlay profile 手动配置与回滚
```

## 通知与右上角卡片

- 数据源是 Windows 通知中心（`UserNotificationListener`），首次使用弹系统授权；权限被拒时列表显示“无法读取通知”，且横幅保持系统原样。
- `NotificationChanged` 事件对未打包应用固定返回 0x80070490（WindowsAppSDK#6172），因此 `internal/notify` 以 800ms 轮询比对 ID 集合检测新增/删除，延迟约一个轮询周期。
- 消息弹窗：手机风格行（32px 应用图标 + 应用名小字 + 标题/正文，右端时间）；logo 提取时裁掉透明边距（素材画布常数倍大于图案），无 logo 的应用用应用名首字母头像占位；列表滚动条用 `Scrollbars(false)` 隐藏（通知/WiFi/蓝牙同）。行悬停出现删除按钮、列表头“清空”全部。删除同步写回系统通知中心（`RemoveNotification`），跨重启生效，会话内另有 ID 墓碑防止刷新回闪；**`ClearNotifications()` 在本环境固定返回 0x80070490，清空改为拉全量 ID 后逐条 Remove**。行点击按 AUMID 启动源应用（`IApplicationActivationManager`）；系统 API 不暴露原通知的激活参数，深链接跳转不支持。
- 右上角卡片：`ToastPresenter` 订阅新增通知（仅运行期间的新通知，存量不弹），锚点挂在顶栏下沿右上角、`PlacementBottomEnd` 定位且窗口右缘贴屏幕右缘，内容用 `Translate`+`AnimateTo` **从屏幕右侧滑入/滑出**（`Shadow:false` + `prepareMenuWindow` 的 `DWMWCP_DONOTROUND`——系统阴影跟随窗口矩形，滑动时会露空框；卡片圆角由 `BuildToastCard` 自带的 `Radius(12)` 提供，不依赖 DWM）；`Focusable=false` 不抢键盘、5 秒自动关闭、多条排队顺序展示；点击内容跳转源应用，X 只关当前卡片。
- 横幅抑制：通知权限允许后，把 `HKCU\...\Notifications\Settings\<AUMID>` 的 `ShowBanner` 置 0 并重启 `WpnUserService_*`（最小权限直连 SCM——`mgr.Connect` 请求 `SC_MANAGER_ALL_ACCESS`，非提权会被拒）。该开关只隐藏右下角横幅，通知仍进通知中心、监听数据不受影响；**全局 `ToastEnabled=0` 会直接丢弃新通知，已实测禁止使用**。原值备份在 `%APPDATA%\gesktop\banner-suppress.bak`，启动时应用并每 15 秒扫描新增来源（新来源的首条横幅可能漏出一次）。退出不自动还原（常驻外壳）；权限被拒的下次启动自动还原。手动还原：`bin\debug\tools\notifyprobe.exe -restore -bak "%APPDATA%\gesktop\banner-suppress.bak"`。

## 构建与启动

- 用 `go tool mygo build -skip-installer -o bin/debug` 构建；mygo CLI 由 `go.mod` 的 tool 指令固定版本。
- 该命令按 GUI 子系统链接 Windows 可执行文件，启动 exe 不会带出命令行窗口；不要用普通 `go build` 覆盖编译产物。
- 应用图标来自 `resources/icon.png`，图形与状态栏左上角的 `menu-black.svg` 相同。
- 产物写入 `bin/debug/windows-amd64/gesktop.exe`，直接启动该文件测试，不复制到其他位置；文件名保持不变以匹配 NVIDIA profile。
- 文件日志写入 `%APPDATA%\<应用名>\logs\gesktop.log`。

## 生命周期契约

1. 主进程获取 `Local\Gesktop` 单实例锁；
2. 启动 guard 前先恢复上次异常退出遗留的状态；
3. guard 写 v2 状态文件，应用 auto-hide，隐藏任务栏，输出 `READY`；
4. 主进程创建壁纸窗口；
5. 主进程创建顶栏窗口，注册 AppBar，验证工作区；
6. 主进程启动全屏策略；
7. 正常退出时依次停止策略、关闭 flyout、`ABM_REMOVE`、恢复任务栏和 auto-hide；
8. guard 检测到主进程退出后再次恢复并删除状态文件；
9. guard 异常退出时由主进程恢复并退出；
10. 下次启动发现残留状态且 owner 已不存在时先恢复再继续；
11. `--restore` 不创建 UI，只恢复状态文件，用于手动救援；
12. `--safe-mode` 不隐藏任务栏、不注册 AppBar，只创建壁纸和 topmost 顶栏，用于排查问题。

退出入口：顶部状态栏菜单 →「退出 Gesktop」；不注册退出快捷键。

## 安全与可靠性边界

可以保证：

- 正常退出恢复任务栏可见性、auto-hide 和工作区；
- 正常退出恢复 Windows Snap Layouts 的原始设置；
- 主进程崩溃或被强杀后由 guard 恢复；
- guard 崩溃后由主进程恢复并退出；
- Explorer 重启后重新隐藏任务栏并重新注册 AppBar；
- 不注入游戏、不 hook 游戏、不修改游戏窗口；
- 不替换 Explorer Shell；
- 启动前任务栏隐藏时退出后仍隐藏。

不能保证：

- guard 和主进程同时被强杀且用户不再启动 Gesktop 时的立即恢复；
- 蓝屏、断电等系统级异常；
- 阻止 `Alt+Tab`、`Ctrl+Alt+Del`、锁屏、任务管理器；
- 阻止独占全屏游戏临时接管显示；
- `ABM_SETSTATE` 在个别 Windows 版本上被 Explorer 忽略时，底部工作区可能需要 `mode=spi` 兜底；
- 非激活顶栏上的 focusable flyout 在所有系统策略下都能取得键盘；
- auto-hide 残留时，用户需要在 Windows 设置中关闭，或运行 `gesktop.exe --restore`；
- profile 未应用或驱动更新重置 profile 时，NVIDIA overlay 不再误判 Gesktop。

## 验证清单

后续单独启动测试时必须覆盖：

1. 启动前任务栏可见，启动后隐藏；
2. 正常退出后任务栏可见性、auto-hide 和工作区恢复；
3. 强杀主进程后任务栏恢复；
4. 强杀 guard 后主进程恢复并退出；
5. 同时强杀主进程和 guard 后，下次启动或 `--restore` 恢复；
6. Explorer 重启后任务栏重新隐藏、AppBar 重新注册；
7. 启动前任务栏隐藏，退出后保持隐藏；
8. guard 启动失败时不留下隐藏任务栏；
9. 普通窗口打开时顶栏可见，任务栏隐藏；
10. 拖动窗口到屏幕顶部时不再出现 Windows 原生 Snap Layouts 布局条；
11. 最大化窗口从 y=32 开始并铺到屏幕底部；
12. Chrome F11、VLC/PotPlayer 全屏时顶栏尽量保留；
13. 已知游戏无边框全屏时顶栏隐藏、AppBar 注销、工作区为整屏；
14. 独占全屏游戏退出后顶栏和任务栏恢复；
15. Alt+Tab 游戏与桌面之间切换不闪烁；
16. 视频全屏时打开菜单，flyout 不被 32px 顶栏裁剪；
17. 菜单键盘、Esc、IME 正常；点击顶栏空白处不抢前台；
18. 双屏和多 DPI 下主屏工作区、副屏任务栏隐藏和恢复正确；
19. 空闲 8 小时 CPU 接近 0，guard 60s watchdog 正常；
20. 状态文件损坏时 fail-safe 显示任务栏并退出；
21. 已应用 `Gesktop` NVIDIA profile 时，全屏模式反复打开/关闭菜单不再出现 Alt+Z 提示；
22. 通知权限允许后右下角横幅被抑制、右上角卡片正常展示/自动关闭/点击跳转；权限被拒时横幅保持系统原样，列表显示“无法读取通知”。

## 文档维护规则

只有满足以下条件的信息才写入本文档：

- 项目级，而非某个任务临时需要；
- 稳定，不随单次会话变化；
- 后续会话必须知道，否则容易做错决策；
- 无法直接从代码结构推断出的约束、取舍或边界。

不要写入：

- 当前会话进展；
- 临时命令和临时路径；
- 一次性 bug 现象；
- 尚未确认的猜测；
- 代码细节说明。
