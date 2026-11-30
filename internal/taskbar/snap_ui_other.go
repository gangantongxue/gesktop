//go:build !windows

package taskbar

func snapshotSnapUI() (*SnapUISettings, error) { return nil, nil }

func applySnapUI() error { return nil }

func restoreSnapUI(*SnapUISettings) error { return nil }
