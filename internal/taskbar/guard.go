package taskbar

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"
)

const guardReady = "READY"

// 事件驱动是主路径；watchdog 只做兜底，2s 轮询仅在事件机制不可用时启用。
const (
	guardWatchdogInterval = 60 * time.Second
	guardFallbackInterval = 2 * time.Second
	// guardStartupSettle 在 READY 后再隐藏一次：AppBar 注册和 auto-hide
	// 动画可能让 Explorer 在启动阶段重新显示任务栏的 2px 触发边。
	guardStartupSettle = 2 * time.Second
)

// RunGuard 是同一可执行文件内的 guard 模式入口。
func RunGuard(args []string) (err error) {
	flags := flag.NewFlagSet("gesktop-taskbar-guard", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	parentPID := flags.Int("parent-pid", 0, "pid of the process to guard")
	stateFile := flags.String("state-file", "", "path of the taskbar state file")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("parse guard flags: %w", err)
	}
	if *parentPID <= 0 {
		return fmt.Errorf("invalid guard parent pid %d", *parentPID)
	}
	if *stateFile == "" {
		return fmt.Errorf("missing guard state file")
	}

	if err := RecoverStaleState(*stateFile); err != nil {
		return fmt.Errorf("recover stale taskbar state: %w", err)
	}

	manager := NewManager()
	snapshot, err := manager.Snapshot()
	if err != nil {
		return fmt.Errorf("snapshot taskbar: %w", err)
	}
	snapshot.Version = stateVersion
	snapshot.OwnerPID = *parentPID
	snapshot.CreatedAt = time.Now().UTC()
	if err := WriteState(*stateFile, snapshot); err != nil {
		return fmt.Errorf("write taskbar state: %w", err)
	}

	// 从调用 Hide 开始就可能已经改了 auto-hide 或隐藏了任务栏；
	// 即使 Hide 返回错误，也必须由 defer 恢复，不能只看它是否成功。
	applied := false
	defer func() {
		if !applied {
			return
		}
		if restoreErr := manager.Restore(snapshot); restoreErr != nil && err == nil {
			err = fmt.Errorf("restore taskbar after guard failure: %w", restoreErr)
		}
		if removeErr := RemoveState(*stateFile); removeErr != nil && err == nil {
			err = fmt.Errorf("remove stale taskbar state: %w", removeErr)
		}
	}()

	applied = true
	changed, err := manager.Hide(&snapshot)
	if err != nil {
		return fmt.Errorf("hide taskbar: %w", err)
	}
	if changed {
		if err := WriteState(*stateFile, snapshot); err != nil {
			return fmt.Errorf("update taskbar state: %w", err)
		}
	}
	if _, err := fmt.Fprintln(os.Stdout, guardReady); err != nil {
		return fmt.Errorf("signal guard readiness: %w", err)
	}

	events := newTaskbarEvents()
	useFallback := false
	if err := events.Start(); err != nil {
		slog.Warn("taskbar guard: event hooks unavailable, fallback to 2s polling", "err", err)
		useFallback = true
	} else {
		defer events.Close()
	}

	recheck := func() error {
		changed, err := manager.Hide(&snapshot)
		if err != nil {
			return fmt.Errorf("reapply taskbar hide: %w", err)
		}
		if changed {
			if err := WriteState(*stateFile, snapshot); err != nil {
				return fmt.Errorf("update taskbar state: %w", err)
			}
		}
		return nil
	}

	done := waitForProcessExit(*parentPID)
	watchdog := time.NewTicker(guardWatchdogInterval)
	defer watchdog.Stop()
	startup := time.NewTimer(guardStartupSettle)
	defer startup.Stop()

	var fallback *time.Ticker
	var fallbackC <-chan time.Time
	if useFallback {
		fallback = time.NewTicker(guardFallbackInterval)
		defer fallback.Stop()
		fallbackC = fallback.C
	}
	signals := events.Signals()

	for {
		select {
		case <-done:
			if err := manager.Restore(snapshot); err != nil {
				return fmt.Errorf("restore taskbar: %w", err)
			}
			applied = false
			if err := RemoveState(*stateFile); err != nil {
				return fmt.Errorf("remove taskbar state: %w", err)
			}
			return nil
		case <-signals:
			if err := recheck(); err != nil {
				return err
			}
		case <-startup.C:
			if err := recheck(); err != nil {
				return err
			}
		case <-watchdog.C:
			if err := recheck(); err != nil {
				return err
			}
		case <-fallbackC:
			if err := recheck(); err != nil {
				return err
			}
		}
	}
}
