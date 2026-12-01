//go:build !windows

package sysinfo

// newStateProvider 在非 Windows 平台返回空实现。
func newStateProvider() stateProvider { return stubStateProvider{} }

type stubStateProvider struct{}

func (stubStateProvider) Start(func(state)) {}
func (stubStateProvider) Refresh()          {}
func (stubStateProvider) Close()            {}
