//go:build !windows

package desktop

// PolicyOptions 在非 Windows 平台保留同样的接口形状。
type PolicyOptions struct {
	Bar         *BarAppBar
	ConfigPath  string
	OnBarHidden func()
	Dock        *DockController
}

// PolicyEngine 在非 Windows 平台上不做全屏检测。
type PolicyEngine struct{}

func StartPolicyEngine(PolicyOptions) (*PolicyEngine, error) {
	return &PolicyEngine{}, nil
}

func (*PolicyEngine) Stop() {}

func (*PolicyEngine) Trigger() {}

func (*PolicyEngine) ToggleManual() {}

func EvaluateForeground(PolicyConfig) (Policy, ForegroundInfo) {
	return PolicyNormal, ForegroundInfo{}
}
