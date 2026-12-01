//go:build !windows

package system

func openSettings(string) error { return nil }
