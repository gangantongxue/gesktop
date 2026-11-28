//go:build !windows

package taskbar

type otherManager struct{}

func newPlatformManager() Manager { return otherManager{} }

func (otherManager) Snapshot() (Snapshot, error) { return Snapshot{Version: stateVersion}, nil }

func (otherManager) Hide(*Snapshot) (bool, error) { return false, nil }

func (otherManager) Restore(Snapshot) error { return nil }
