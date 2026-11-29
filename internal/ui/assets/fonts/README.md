# 随应用分发的字体

Gesktop 不依赖用户机器安装字体，下面四个 TTF 由 `internal/ui/fonts.go` 用 `go:embed` 打包并在启动时注册。

| 字体 | 版本 | 文件 | 用途 |
| --- | --- | --- | --- |
| JetBrains Mono | 2.304 | `JetBrainsMono-Regular.ttf`、`JetBrainsMono-Medium.ttf` | 拉丁字符、数字 |
| Sarasa Mono SC（更纱黑体 SC） | 1.0.44 | `SarasaMonoSC-SemiBold.ttf` | 中文（只注册 SemiBold，避免中文落到偏细的常规字面） |

两套字体均遵循 SIL Open Font License 1.1，完整许可证见同目录的 `JetBrainsMono-OFL.txt` 与 `SarasaMonoSC-OFL.txt`。

主题字体顺序为 `JetBrains Mono, Sarasa Mono SC`：JetBrains Mono 不含中文字形，中文自动回退到等宽的 Sarasa Mono SC。下载源分别为 `JetBrains/JetBrainsMono` 与 `be5invis/Sarasa-Gothic` 的 GitHub release。
