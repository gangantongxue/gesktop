// Package bluetooth 查询蓝牙开关状态和已配对设备，切换蓝牙无线电开关，
// 并提供附近设备扫描、配对、连接/断开与取消配对操作。
//
// 扫描使用经典蓝牙 inquiry，只发现经典/双模可发现设备，不覆盖纯 BLE 设备；
// 连接/断开对音频设备走 AudioPlaybackConnection，其余设备经已安装服务开关，
// 不支持的设备返回明确错误。所有阻塞操作应在 goroutine 中调用。
package bluetooth

// Device 是一个已配对/已记住或扫描到的蓝牙设备。
type Device struct {
	Name       string
	Address    uint64
	Connected  bool
	Remembered bool
	// Paired 即 BLUETOOTH_DEVICE_INFO.fAuthenticated，表示已完成配对。
	Paired bool
}
