package taskbar

import (
	"flag"
	"fmt"
	"os"
	"time"
)

const guardReady = "READY"

const guardRecheckInterval = 500 * time.Millisecond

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

	hidden := false
	defer func() {
		if !hidden {
			return
		}
		if restoreErr := manager.Restore(snapshot); restoreErr != nil && err == nil {
			err = fmt.Errorf("restore taskbar after guard failure: %w", restoreErr)
		}
		if removeErr := RemoveState(*stateFile); removeErr != nil && err == nil {
			err = fmt.Errorf("remove stale taskbar state: %w", removeErr)
		}
	}()

	changed, err := manager.Hide(&snapshot)
	if err != nil {
		return fmt.Errorf("hide taskbar: %w", err)
	}
	hidden = true
	if changed {
		if err := WriteState(*stateFile, snapshot); err != nil {
			return fmt.Errorf("update taskbar state: %w", err)
		}
	}
	if _, err := fmt.Fprintln(os.Stdout, guardReady); err != nil {
		return fmt.Errorf("signal guard readiness: %w", err)
	}

	done := waitForProcessExit(*parentPID)
	ticker := time.NewTicker(guardRecheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			if err := manager.Restore(snapshot); err != nil {
				return fmt.Errorf("restore taskbar: %w", err)
			}
			if err := RemoveState(*stateFile); err != nil {
				return fmt.Errorf("remove taskbar state: %w", err)
			}
			hidden = false
			return nil
		case <-ticker.C:
			changed, err := manager.Hide(&snapshot)
			if err != nil {
				return fmt.Errorf("reapply taskbar hide: %w", err)
			}
			if changed {
				if err := WriteState(*stateFile, snapshot); err != nil {
					return fmt.Errorf("update taskbar state: %w", err)
				}
			}
		}
	}
}
