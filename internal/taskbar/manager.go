package taskbar

// Manager 抽象任务栏窗口的可逆状态变更。
// Hide 会在发现新任务栏窗口时更新传入的快照，保证 Explorer 重启后也能恢复。
type Manager interface {
	Snapshot() (Snapshot, error)
	Hide(*Snapshot) (bool, error)
	Restore(Snapshot) error
}

// NewManager 返回当前平台的任务栏管理器。
func NewManager() Manager { return newPlatformManager() }
