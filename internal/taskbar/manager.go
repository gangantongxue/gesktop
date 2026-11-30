package taskbar

// Manager 抽象任务栏窗口的可逆状态变更。
// Hide 会在发现新任务栏窗口时更新传入的快照，保证 Explorer 重启后也能恢复。
// Hide 还负责 auto-hide 与工作区兜底；FailSafe 只在状态文件损坏时使用。
type Manager interface {
	Snapshot() (Snapshot, error)
	Hide(*Snapshot) (bool, error)
	Restore(Snapshot) error
	FailSafe() error
}

// NewManager 返回当前平台的任务栏管理器。
func NewManager() Manager { return newPlatformManager() }
