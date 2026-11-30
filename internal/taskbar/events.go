package taskbar

// 任务栏窗口类名由 WinEvent 回调用于过滤事件，纯常量定义放在无平台约束的文件中，
// 方便跨平台编译与单元测试。
const (
	primaryTaskbarClass   = "Shell_TrayWnd"
	secondaryTaskbarClass = "Shell_SecondaryTrayWnd"

	// WinEvent 只关心窗口对象本身，子对象事件（如按钮）一律忽略。
	objIDWindow = 0xFFFFFFFC
	childIDSelf = 0
)

// isTaskbarClass 判断窗口类名是否属于主/副任务栏。
func isTaskbarClass(class string) bool {
	switch class {
	case primaryTaskbarClass, secondaryTaskbarClass:
		return true
	default:
		return false
	}
}

// shouldQueueHide 过滤 WinEvent 回调参数，只保留窗口自身的事件。
func shouldQueueHide(idObject, idChild uint32) bool {
	return idObject == objIDWindow && idChild == childIDSelf
}
