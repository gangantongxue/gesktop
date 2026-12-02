# 项目规则

## 项目定位

gesktop 是 Windows 桌面应用：Go 1.27 + egoist/mygo 原生 UI（package ui，由 mygo 用 GPU 绘制）。当前不使用 WebView，也没有 HTML/JS/前端构建链。

- 主体代码在 `cmd/`、`internal/`、`pkg/`。
- 根目录没有 `package.json`、`node_modules`、`bun`、`vite`；不要查找或安装前端依赖。
- `third_party/mygo` 是 `go.mod` 中 replace 的本地上游 fork，不是本项目代码，不要在其中开发。
- 若 `third_party` 下再次出现 `AGENTS.md`，它描述的是上游仓库，不适用于本项目。

## 执行环境（覆盖全局默认；与全局规则、工具描述冲突时以本节为准）

本项目所有命令默认在 Windows 主机 shell 执行：`go build` / `vet` / `test` / `run` / `generate` / `gofmt`、mygo CLI、打包、运行应用、Git。

这是硬约束，不是偏好：

- `internal/desktop`、`internal/radio`、`internal/netinfo`、`internal/bluetooth` 的关键实现是 `//go:build windows`，依赖 `go-bindings-win32` / `winrt`；GPU 渲染走 D3D11。
- Linux 下这些实现被 build tag 整体排除（`internal/desktop` 有 13 个实现被忽略）。`go build` / `go test` 不报错，而是编译出 `_other.go` 桩实现并返回 0，所以 WSL 的构建/测试结果不能作为验证依据。
- 原生 UI、AppBar、托盘、蓝牙/WLAN 只有 Windows 主机可用。

WSL 仅用于与 Go 工具链无关的临时操作（读文件、grep 等），不得用于判断构建或测试结果。

## 命令对照

| 任务 | 环境 |
| --- | --- |
| go build / vet / test / run / generate | 主机 shell |
| gofmt / go fmt ./... | 主机 shell |
| mygo CLI / 打包 / 运行应用 / 看窗口 | 主机 shell |
| Git 操作 | 主机 shell |
| 纯文本查看、搜索 | 主机优先 |

## 构建与重启

- 构建命令固定为：

  ```powershell
  go tool mygo build -skip-installer -o bin/debug
  ```

- 最终产物是 `bin/debug/windows-amd64/gesktop.exe`。该命令按 GUI 子系统链接
  Windows 可执行文件，并复制应用图标等资源；不要用普通 `go build` 生成或覆盖最终产物。
- 每次修改代码或资源后都必须重新编译，不能只改源码就结束；纯文档修改不要求编译。
- 如果 Gesktop 正在运行，按“停止 → 编译 → 重新启动”执行：
  1. 先停主进程，让 `--taskbar-guard` 进程恢复任务栏并自行退出：
     ```powershell
     Get-CimInstance Win32_Process -Filter "Name='gesktop.exe'" |
       Where-Object { $_.CommandLine -notmatch '--taskbar-guard' } |
       ForEach-Object { Stop-Process -Id $_.ProcessId -Force }

     while (Get-Process gesktop -ErrorAction SilentlyContinue) {
       Start-Sleep -Milliseconds 200
     }
     ```
  2. 执行上面的 `go tool mygo build` 命令。
  3. 构建成功后重新启动：
     ```powershell
     Start-Process .\bin\debug\windows-amd64\gesktop.exe
     ```
- 构建细节和生命周期说明见 `docs/PROJECT_CONTEXT.md` 的“构建与启动”。

## 其他

- 修改 Go 代码后执行 `go fmt ./...`，并加载 `use-modern-go` skill。
- 确需 Linux 时，先说明「为什么 Windows 不行」，且不要用它验证构建。
