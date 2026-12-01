// Package bluetooth 查询蓝牙开关状态和已配对设备，并切换蓝牙无线电开关。
//
// 不实现应用内发现/配对；配对和连接交给系统设置。
package bluetooth

// Device 是一个已配对/已记住的蓝牙设备。
type Device struct {
	Name       string
	Connected  bool
	Remembered bool
}
