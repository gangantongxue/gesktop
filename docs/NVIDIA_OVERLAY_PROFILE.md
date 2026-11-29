# NVIDIA overlay profile 手动配置

本文记录当前阶段为 `gesktop.exe` 关闭 NVIDIA App overlay 的手动步骤。当前不在程序启动时修改 NVIDIA 配置；安装器加入后由安装器复用同一 profile 方案。

## 目标

- profile：`Gesktop`
- 应用：`gesktop.exe`
- 设置：`0x809D5F60 = 0x10000000`
- 作用：只对 `gesktop.exe` 关闭 NVIDIA App overlay，不影响其他游戏和应用
- 权限：需要管理员权限

## 使用 NVIDIA Profile Inspector

1. 下载 NVIDIA Profile Inspector，并以管理员身份运行。
2. 新建 profile，名称填 `Gesktop`。
3. 把实际运行的 `gesktop.exe` 添加到该 profile。生产环境必须使用安装后的真实 exe 路径。
4. 打开 `Show unknown settings`（显示未知设置）。
5. 搜索设置 ID `0x809D5F60`（不同版本可能显示为 `NVIDIA App Overlay - Flags`）。
6. 把值设为 `0x10000000`。
7. 点击 `Apply changes` 保存。
8. 重启 Gesktop。

## 使用 NVAPI DRS（未来安装器）

安装器可以在管理员上下文中通过 NVAPI DRS 完成同样的操作：

1. `NvAPI_Initialize`
2. `NvAPI_DRS_CreateSession`
3. `NvAPI_DRS_LoadSettings`
4. 查找或创建 profile `Gesktop`
5. 查找或创建 application `gesktop.exe`
6. `NvAPI_DRS_SetSetting` 写入 `0x809D5F60 = 0x10000000`
7. `NvAPI_DRS_SaveSettings`
8. `NvAPI_DRS_DestroySession`

该路径需要管理员权限，不能在普通权限启动阶段静默执行。安装器加入后，由安装器负责 profile；程序启动阶段不做 NVIDIA 配置修改。

## 验证

- NVIDIA Profile Inspector 中可以看到 `Gesktop` profile，包含 `gesktop.exe`，设置值为 `0x10000000`。
- 启动 Gesktop；程序当前始终使用全屏窗口。
- 反复打开、关闭顶部左侧菜单，不应再出现 Alt+Z 提示。
- 如果 NVIDIA App 的 MCP 服务可用，查询 `nvapp_overlay_get_current_game_info` 应返回 `running:false`。

## 回滚

- 在 NVIDIA Profile Inspector 中删除 `Gesktop` profile，或移除其中的 `gesktop.exe` / `0x809D5F60` 设置。
- 重启 Gesktop 和 NVIDIA App 后确认提示不再出现。

## 注意事项

- 该设置是社区验证的 per-app overlay 关闭标志，不是 NVIDIA 官方 API。
- NVIDIA 驱动更新可能重置 profile，需要重新应用。
- profile 以 exe 名称 `gesktop.exe` 匹配；如果可执行文件改名，需要重新添加。
- 修改前可在 NVIDIA App/服务停止时备份 `%ProgramData%\NVIDIA Corporation\Drs`，仅作为本机回滚保障，不纳入项目仓库。
