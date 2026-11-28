package taskbar

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const guardReadyTimeout = 5 * time.Second

// Controller 管理 guard 子进程的生命周期和最终兜底恢复。
type Controller struct {
	stateFile string
	manager   Manager
	cmd       *exec.Cmd
	onLost    func(error)

	mu      sync.Mutex
	stopped bool

	stopOnce    sync.Once
	stopErr     error
	restoreOnce sync.Once
	restoreErr  error
	cleanupOnce sync.Once
	cleanupErr  error
}

// StartController 先启动 guard，确认任务栏已经隐藏后才返回。
// guard 不可用时不会留下“任务栏已隐藏但无人恢复”的状态。
func StartController(stateFile string, onLost func(error)) (*Controller, error) {
	if stateFile == "" {
		return nil, fmt.Errorf("missing taskbar state file")
	}
	if err := RecoverStaleState(stateFile); err != nil {
		return nil, fmt.Errorf("recover stale taskbar state: %w", err)
	}

	executable, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve executable: %w", err)
	}
	cmd := exec.Command(
		executable,
		"--taskbar-guard",
		"--parent-pid", strconv.Itoa(os.Getpid()),
		"--state-file", stateFile,
	)
	configureGuardCmd(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open guard stdout: %w", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start taskbar guard: %w", err)
	}

	c := &Controller{
		stateFile: stateFile,
		manager:   NewManager(),
		cmd:       cmd,
		onLost:    onLost,
	}

	ready := make(chan error, 1)
	go func() {
		reader := bufio.NewReader(stdout)
		line, err := reader.ReadString('\n')
		if err != nil {
			ready <- fmt.Errorf("read taskbar guard readiness: %w", err)
			return
		}
		if strings.TrimSpace(line) != guardReady {
			ready <- fmt.Errorf("unexpected taskbar guard readiness %q", strings.TrimSpace(line))
			return
		}
		ready <- nil
	}()

	timer := time.NewTimer(guardReadyTimeout)
	defer timer.Stop()
	select {
	case err := <-ready:
		if err != nil {
			if stopErr := c.stopAndWait(); stopErr != nil {
				err = errors.Join(err, stopErr)
			}
			if restoreErr := c.restoreAndCleanup(); restoreErr != nil {
				err = errors.Join(err, restoreErr)
			}
			return nil, err
		}
	case <-timer.C:
		err := fmt.Errorf("timed out waiting for taskbar guard")
		if stopErr := c.stopAndWait(); stopErr != nil {
			err = errors.Join(err, stopErr)
		}
		if restoreErr := c.restoreAndCleanup(); restoreErr != nil {
			err = errors.Join(err, restoreErr)
		}
		return nil, err
	}

	go c.waitGuard()
	return c, nil
}

// Restore 从状态文件恢复任务栏窗口，但不删除状态文件。
// 状态文件由 guard 在确认主进程退出后清理；guard 异常退出时由 waitGuard 清理。
// 重复调用只会执行一次。
func (c *Controller) Restore() error {
	c.restoreOnce.Do(func() {
		snapshot, err := ReadState(c.stateFile)
		if errors.Is(err, errStateNotFound) {
			return
		}
		if err != nil {
			c.restoreErr = fmt.Errorf("read taskbar state: %w", err)
			return
		}
		if err := c.manager.Restore(snapshot); err != nil {
			c.restoreErr = fmt.Errorf("restore taskbar: %w", err)
		}
	})
	return c.restoreErr
}

// CleanupState 删除状态文件；只在 guard 已退出或 guard 启动失败时调用。
func (c *Controller) CleanupState() error {
	c.cleanupOnce.Do(func() {
		c.cleanupErr = RemoveState(c.stateFile)
	})
	return c.cleanupErr
}

func (c *Controller) restoreAndCleanup() error {
	return errors.Join(c.Restore(), c.CleanupState())
}

func (c *Controller) waitGuard() {
	err := c.cmd.Wait()
	if c.isStopped() {
		return
	}
	c.markStopped()
	if err == nil {
		err = errors.New("taskbar guard exited unexpectedly")
	} else {
		err = fmt.Errorf("taskbar guard exited: %w", err)
	}
	if restoreErr := c.restoreAndCleanup(); restoreErr != nil {
		err = errors.Join(err, restoreErr)
	}
	if c.onLost != nil {
		c.onLost(err)
	}
}

func (c *Controller) stopAndWait() error {
	c.markStopped()
	c.stopOnce.Do(func() {
		if c.cmd.Process == nil {
			return
		}
		var killErr error
		if err := c.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			killErr = err
		}
		waitErr := c.cmd.Wait()
		var exitErr *exec.ExitError
		processGone := waitErr == nil || errors.As(waitErr, &exitErr)
		if waitErr != nil && !processGone {
			c.stopErr = errors.Join(c.stopErr, fmt.Errorf("wait taskbar guard: %w", waitErr))
		}
		// guard 已经退出时 Kill 可能返回 ACCESS_DENIED，这种情况不应算作失败。
		if killErr != nil && !processGone {
			c.stopErr = errors.Join(c.stopErr, fmt.Errorf("kill taskbar guard: %w", killErr))
		}
	})
	return c.stopErr
}

func (c *Controller) markStopped() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = true
}

func (c *Controller) isStopped() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stopped
}
