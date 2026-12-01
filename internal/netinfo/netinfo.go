// Package netinfo 提供当前网络类型、WiFi 状态以及 WiFi 扫描/连接能力。
//
// 状态查询与事件监听是分开的：Current 返回一次快照，Watch 注册系统通知，
// 网络变化时回调一次。WiFi 扫描、连接只在面板打开或用户操作时执行。
package netinfo

import "errors"

// NetworkKind 是当前默认路由使用的网络类型。
type NetworkKind uint8

const (
	NetworkNone NetworkKind = iota
	NetworkEthernet
	NetworkWiFi
)

// State 是一次网络状态快照。
type State struct {
	Kind        NetworkKind
	WiFiEnabled bool
	WiFiSSID    string
	WiFiSignal  int // 0-100
}

// Up 报告是否存在可用的默认网络。
func (s State) Up() bool { return s.Kind != NetworkNone }

// Network 是扫描到的 WiFi 网络。
type Network struct {
	SSID         string
	Signal       int
	Secure       bool
	ProfileKnown bool
	Connected    bool
	// Auth/Cipher 是 DOT11_AUTH_ALGORITHM / DOT11_CIPHER_ALGORITHM，
	// 用于创建正确的连接 profile。
	Auth   uint32
	Cipher uint32
}

// Enterprise 报告该网络是否需要 802.1X / 企业认证。
func (n Network) Enterprise() bool {
	switch n.Auth {
	case 3, 6, 8, 11: // WPA/WPA2/WPA3 企业
		return true
	}
	return false
}

// ErrPasswordRequired 表示加密网络需要密码。
var ErrPasswordRequired = errors.New("wifi password required")
