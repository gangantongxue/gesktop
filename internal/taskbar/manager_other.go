//go:build !windows

package taskbar

type otherManager struct{}

func newPlatformManager() Manager { return otherManager{} }

func (otherManager) Snapshot() (Snapshot, error) {
	return Snapshot{Version: stateVersion, Mode: modeAutoHide}, nil
}

func (otherManager) Hide(*Snapshot) (bool, error) { return false, nil }

func (otherManager) Restore(Snapshot) error { return nil }

func (otherManager) FailSafe() error { return nil }

func applyFullPrimaryWorkArea() error { return nil }

func applyTopPrimaryWorkArea(int32) error { return nil }
