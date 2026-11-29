# Gesktop 项目全局信息

本文档只记录**项目级、稳定、跨会话**需要的信息，帮助后续会话快速接手。
不记录当前会话进度、临时命令、调试过程或可直接从代码读出的实现细节。

## 项目目标

Gesktop 要以全屏 app 的形式实现一个自定义桌面系统：

- 使用 Go 和 `github.com/egoist/mygo`；
- 使用 MyGo Native UI；
- 不使用 WebView；
- 资源占用尽可能低；
- 窗口无边框、无系统标题栏、无右上角最小化/最大化/关闭按钮；
- 主桌面不置顶，其他应用和游戏可以正常覆盖它；
- Windows 任务栏在 Gesktop 运行期间隐藏，退出后恢复原状。

## 技术边界

- Go 模块：`gesktop`；
- Go 版本：由 `go.mod` 决定，当前 MyGo v0.10.0 要求 Go 1.27.3 以上；
- 当前平台优先级：Windows；
- UI：`Content: ui.View(...)`；
- 禁止使用 `URL`、`Page`、`ui.WebView`；
- 发布时可考虑 `-tags=mygo_nowebview`。

## 已确认的全局架构决策

### 任务栏策略

当前阶段采用**可逆隐藏**，不是 Shell Launcher，也不是 Assigned Access：

- 保留 Explorer；
- 不修改注册表任务栏设置；
- 不重启或杀死 explorer.exe；
- 不替换系统 Shell；
- 只通过 Win32 窗口显隐临时隐藏任务栏；
- 退出时恢复到启动前状态。

启动前可见的任务栏退出后恢复可见；启动前隐藏的任务栏退出后保持隐藏。

### Guard 进程

任务栏隐藏由独立 guard 保证可恢复：

- 同一可执行文件通过 `--taskbar-guard` 进入 guard 模式；
- guard 快照任务栏状态、隐藏任务栏、等待主进程退出；
- 主进程异常退出时由 guard 恢复任务栏；
- guard 不可用时主进程不允许继续隐藏任务栏；
- 状态文件写入用户数据目录，文件名 `taskbar-guard.json`。

### 主窗口策略

- `Frameless: true`；
- `FullScreen: true`；
- `SkipTaskbar: true`；
- `AutoHideMenuBar: true`；
- `AlwaysOnTop: false`；
- 不设置 `StateKey`；
- 不使用透明窗口；
- 不使用 `OnLeaveFullScreen` 强制抢回前台。

“让出位置”表示应用和游戏可以覆盖 Gesktop，不表示恢复 Windows 默认桌面。

### NVIDIA overlay profile（当前手动阶段）

当前阶段程序始终以全屏窗口运行；NVIDIA overlay 由本地手动写入的 per-app profile 关闭，不在程序启动阶段修改 NVIDIA 配置。

- profile 名：`Gesktop`；
- 应用名：`gesktop.exe`；
- 设置：`0x809D5F60 = 0x10000000`（仅对该程序关闭 NVIDIA App overlay）；
- 需要管理员权限；可用 NVAPI DRS 写入，或在 NVIDIA Profile Inspector 中创建同名 profile 并添加该 exe 后设置上述值；
- profile 写入后，NVIDIA App 不再把 Gesktop 识别为运行中的游戏，菜单反复打开也不会再出现 “按 Alt+Z” 提示；
- 驱动更新可能重置 profile；未应用 profile 时 NVIDIA 仍可能误判，需要重新应用。

安装器加入后，由安装器在管理员上下文中写入同一个 profile；程序启动阶段不做 NVIDIA 配置修改。详细手动步骤见 `docs/NVIDIA_OVERLAY_PROFILE.md`。

## 目录职责

```text
cmd/gesktop              程序入口；同时承载 guard 模式
internal/taskbar         任务栏快照、隐藏、恢复、guard 和 controller
internal/desktop         主窗口配置
internal/ui              Native UI 根视图与顶部状态栏
internal/ui/assets       状态栏菜单图标 SVG 资源（黑/白两版）
resources/icon.png       应用图标，由 menu-black.svg 栅格化得到
mygo.json                MyGo 构建配置（入口、应用名、图标）
docs/PROJECT_CONTEXT.md  本文件，项目全局信息
docs/NVIDIA_OVERLAY_PROFILE.md  NVIDIA overlay profile 手动配置与回滚
```

## 构建与启动

- 用 `go tool mygo build -skip-installer -o bin/debug` 构建；mygo CLI 由 `go.mod` 的 tool 指令固定版本。
- 该命令按 GUI 子系统链接 Windows 可执行文件，启动 exe 不会带出命令行窗口；不要用普通 `go build` 覆盖 `bin/debug/gesktop.exe`。
- 应用图标来自 `resources/icon.png`，图形与状态栏左上角的 `menu-black.svg` 相同。
- 产物写入 `bin/debug/windows-amd64/`；当前调试入口是复制到 `bin/debug/gesktop.exe` 的那份，文件名保持不变以匹配 NVIDIA profile。

## 生命周期契约

1. 主进程启动后创建 guard；
2. guard 写状态文件、隐藏任务栏、输出 READY；
3. 主进程收到 READY 后创建全屏窗口；
4. 运行期间 guard 周期性检查新出现的任务栏窗口并隐藏；
5. 主进程正常退出时只做窗口显示层的兜底恢复，不删除状态文件；
6. guard 检测到主进程退出后再次恢复任务栏并删除状态文件；
7. guard 异常退出时由主进程恢复窗口并清理状态文件；
8. 下次启动发现上次残留状态且 owner 已不存在时先恢复再继续。

退出入口：顶部状态栏左侧图标的菜单 →「退出 Gesktop」，这是用户主动退出的唯一方式，不注册退出快捷键。

## 安全与可靠性边界

可以保证：

- 正常退出恢复；
- 主进程崩溃或被强杀后由 guard 恢复；
- Explorer 重启后重新隐藏任务栏；
- 不修改用户任务栏配置；
- 启动前任务栏隐藏时退出后仍隐藏。

不能保证：

- guard 自身也被强杀且用户不再启动 Gesktop 时的立即恢复；
- 蓝屏、断电等系统级异常；
- 阻止 `Alt+Tab`、`Ctrl+Alt+Del`、锁屏、任务管理器；
- 阻止独占全屏游戏临时接管显示；
- profile 未应用或驱动更新重置 profile 时，NVIDIA overlay 不再误判 Gesktop。

如果需要上述绝对恢复，需要额外的系统服务或计划任务，当前阶段不做。

## 验证清单

后续单独启动测试时必须覆盖：

1. 启动前任务栏可见，启动后隐藏；
2. 正常退出后任务栏恢复；
3. 强杀主进程后任务栏恢复；
4. Explorer 重启后任务栏重新隐藏；
5. 退出后任务栏再次恢复；
6. 多显示器主/副任务栏均隐藏和恢复；
7. 启动前任务栏隐藏，退出后保持隐藏；
8. guard 启动失败时不留下隐藏任务栏；
9. 打开普通窗口应用时，未覆盖区域仍是 Gesktop；
10. 全屏游戏退出后回到 Gesktop；
11. 已应用 `Gesktop` NVIDIA profile 时，全屏模式反复打开/关闭菜单不再出现 Alt+Z 提示；
12. 驱动更新或 profile 被移除后，重新应用并确认全屏菜单不再触发提示。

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
