//go:build !windows

package sysinfo

// newMetricsProvider 在非 Windows 平台返回空实现，便于交叉编译。
func newMetricsProvider() metricsProvider { return stubMetricsProvider{} }

type stubMetricsProvider struct{}

func (stubMetricsProvider) Sample() metrics { return metrics{} }
func (stubMetricsProvider) Close()          {}
