// Package radio 封装 Windows.Devices.Radios，用于查询和切换 WiFi/蓝牙开关。
//
// 只在用户操作或面板打开时调用，不注册任何常驻轮询。
package radio

// Kind 是无线电类型。
type Kind uint8

const (
	KindWiFi Kind = iota
	KindBluetooth
)
