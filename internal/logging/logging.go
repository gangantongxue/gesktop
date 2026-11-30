// Package logging 初始化应用与 guard 共用的日志文件。
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// Setup 把日志同时写到 stderr 和用户日志目录。
// GUI 子系统启动时 stderr 通常不可见，文件日志是排查 guard、AppBar
// 和全屏策略问题的主要入口。返回的 close 必须在进程退出前调用。
func Setup() (close func(), err error) {
	dir, pathErr := mygo.App.Path(mygo.PathLogs)
	if pathErr != nil {
		installStderr()
		return func() {}, fmt.Errorf("resolve log directory: %w", pathErr)
	}
	file, openErr := os.OpenFile(filepath.Join(dir, "gesktop.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openErr != nil {
		installStderr()
		return func() {}, fmt.Errorf("open log file: %w", openErr)
	}
	// 文件放在 stderr 前面：GUI 子系统从 Explorer 启动时 stderr 可能无效，
	// MultiWriter 在第一个 writer 失败后就不会再写后面的 writer。
	writer := io.MultiWriter(file, os.Stderr)
	slog.SetDefault(slog.New(slog.NewTextHandler(writer, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return func() { _ = file.Close() }, nil
}

func installStderr() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})))
}
