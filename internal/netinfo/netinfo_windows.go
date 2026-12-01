//go:build windows

package netinfo

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"
	"unsafe"

	"gesktop/internal/radio"

	"golang.org/x/sys/windows"
)

// Current 返回当前网络类型、WiFi 开关状态和当前连接信息。
func Current() State {
	state := State{}
	client, err := openWLAN()
	if err == nil {
		defer client.close()
		if infos, listErr := client.interfaces(); listErr == nil {
			for _, info := range infos {
				if client.radioOn(&info.GUID) {
					state.WiFiEnabled = true
				}
				if ssid, signal, ok := client.currentConnection(&info.GUID); ok {
					state.WiFiSSID = ssid
					state.WiFiSignal = signal
				}
			}
		}
	}
	state.Kind = defaultRouteKind()
	if state.Kind == NetworkNone && state.WiFiSSID != "" {
		state.Kind = NetworkWiFi
	}
	return state
}

// SetWiFiEnabled 通过 WinRT Radio 打开或关闭 WiFi。
func SetWiFiEnabled(enabled bool) error {
	invalidateWiFiCache()
	err := radio.SetEnabled(radio.KindWiFi, enabled)
	switch {
	case errors.Is(err, radio.ErrDenied):
		return errors.New("系统未允许应用控制 WiFi 开关，请在设置中允许")
	case errors.Is(err, radio.ErrUnavailable):
		return errors.New("未检测到 WiFi 适配器")
	default:
		return err
	}
}

// ScanWiFi 返回附近的 WiFi 网络，20 秒内复用上次扫描结果。
// 调用方应在 goroutine 中运行。
func ScanWiFi() ([]Network, error) {
	if networks, ok := cachedWiFi(); ok {
		return networks, nil
	}
	return scanWiFi(true)
}

// ScanWiFiFresh 强制重新扫描 WiFi，用于用户点击“刷新”。
// 调用方应在 goroutine 中运行。
func ScanWiFiFresh() ([]Network, error) {
	return scanWiFi(true)
}

func scanWiFi(force bool) ([]Network, error) {
	if !force {
		if networks, ok := cachedWiFi(); ok {
			return networks, nil
		}
	}
	client, err := openWLAN()
	if err != nil {
		return nil, fmt.Errorf("WiFi 服务不可用: %w", err)
	}
	defer client.close()

	infos, err := client.interfaces()
	if err != nil {
		return nil, err
	}
	if len(infos) == 0 {
		return nil, errors.New("未检测到无线网卡")
	}

	scanned := false
	for _, info := range infos {
		if err := client.scan(&info.GUID); err == nil {
			scanned = true
		}
	}
	if !scanned {
		return nil, errors.New("无法扫描 WiFi")
	}

	// WlanScan 是异步的；这里只等一次，不轮询。
	time.Sleep(1200 * time.Millisecond)

	bySSID := make(map[string]Network)
	for _, info := range infos {
		networks, listErr := client.availableNetworks(&info.GUID)
		if listErr != nil {
			continue
		}
		for _, network := range networks {
			if old, ok := bySSID[network.SSID]; !ok || network.Signal > old.Signal {
				if ok {
					network.ProfileKnown = network.ProfileKnown || old.ProfileKnown
					network.Connected = network.Connected || old.Connected
				}
				bySSID[network.SSID] = network
			}
		}
	}
	out := make([]Network, 0, len(bySSID))
	for _, network := range bySSID {
		out = append(out, network)
	}
	slices.SortFunc(out, func(a, b Network) int {
		switch {
		case a.Connected != b.Connected:
			if a.Connected {
				return -1
			}
			return 1
		case a.Signal != b.Signal:
			return b.Signal - a.Signal
		default:
			return strings.Compare(a.SSID, b.SSID)
		}
	})
	storeWiFi(out)
	return out, nil
}

// ConnectWiFi 连接指定 WiFi。已有 profile 时直接连接，否则创建 per-user profile。
// 密码只在内存中使用，不会写入应用配置。调用方应在 goroutine 中运行。
func ConnectWiFi(ssid, password string) error {
	client, err := openWLAN()
	if err != nil {
		return fmt.Errorf("WiFi 服务不可用: %w", err)
	}
	defer client.close()

	infos, err := client.interfaces()
	if err != nil {
		return err
	}
	if len(infos) == 0 {
		return errors.New("未检测到无线网卡")
	}

	var (
		targetInfo *windows.GUID
		target     Network
		found      bool
	)
	for i := range infos {
		networks, listErr := client.availableNetworks(&infos[i].GUID)
		if listErr != nil {
			continue
		}
		for _, network := range networks {
			if network.SSID != ssid {
				continue
			}
			if !found || network.Signal > target.Signal {
				targetInfo = &infos[i].GUID
				target = network
				found = true
			}
		}
	}
	if !found {
		return errors.New("网络不在范围内")
	}
	if target.Enterprise() {
		return errors.New("企业网络请在设置中连接")
	}

	if !target.ProfileKnown {
		if target.Secure && password == "" {
			return ErrPasswordRequired
		}
		if err := client.setProfile(targetInfo, ssid, password, target); err != nil {
			return err
		}
	}
	if err := client.connect(targetInfo, ssid); err != nil {
		return err
	}
	if err := client.waitConnected(targetInfo, ssid); err != nil {
		return err
	}
	invalidateWiFiCache()
	return nil
}

// DisconnectWiFi 断开当前 WiFi。
func DisconnectWiFi() error {
	client, err := openWLAN()
	if err != nil {
		return fmt.Errorf("WiFi 服务不可用: %w", err)
	}
	defer client.close()

	infos, err := client.interfaces()
	if err != nil {
		return err
	}
	if len(infos) == 0 {
		return errors.New("未检测到无线网卡")
	}
	var lastErr error
	for _, info := range infos {
		if err := client.disconnect(&info.GUID); err == nil {
			invalidateWiFiCache()
			return nil
		} else {
			lastErr = err
		}
	}
	if lastErr != nil {
		return lastErr
	}
	return nil
}

// defaultRouteKind 使用默认路由接口判断当前是有线还是无线。
func defaultRouteKind() NetworkKind {
	sa := &windows.SockaddrInet4{}
	var index uint32
	if err := windows.GetBestInterfaceEx(sa, &index); err == nil {
		if kind := adapterKind(index); kind != NetworkNone {
			return kind
		}
	}
	return anyAdapterKind()
}

func adapterKind(index uint32) NetworkKind {
	adapters, err := listAdapters()
	if err != nil {
		return NetworkNone
	}
	for _, a := range adapters {
		if a.index != index || a.operStatus != windows.IfOperStatusUp {
			continue
		}
		switch a.ifType {
		case windows.IF_TYPE_ETHERNET_CSMACD:
			return NetworkEthernet
		case windows.IF_TYPE_IEEE80211:
			return NetworkWiFi
		}
	}
	return NetworkNone
}

func anyAdapterKind() NetworkKind {
	adapters, err := listAdapters()
	if err != nil {
		return NetworkNone
	}
	ethernet, wifi := false, false
	for _, a := range adapters {
		if a.operStatus != windows.IfOperStatusUp {
			continue
		}
		switch a.ifType {
		case windows.IF_TYPE_ETHERNET_CSMACD:
			ethernet = true
		case windows.IF_TYPE_IEEE80211:
			wifi = true
		}
	}
	switch {
	case ethernet:
		return NetworkEthernet
	case wifi:
		return NetworkWiFi
	default:
		return NetworkNone
	}
}

type adapterInfo struct {
	index      uint32
	ifType     uint32
	operStatus uint32
}

func listAdapters() ([]adapterInfo, error) {
	size := uint32(15_000)
	for range 4 {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(
			windows.AF_UNSPEC,
			windows.GAA_FLAG_SKIP_ANYCAST|windows.GAA_FLAG_SKIP_MULTICAST|windows.GAA_FLAG_SKIP_DNS_SERVER,
			0,
			first,
			&size,
		)
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var out []adapterInfo
		for p := first; p != nil; p = p.Next {
			out = append(out, adapterInfo{
				index:      p.IfIndex,
				ifType:     p.IfType,
				operStatus: p.OperStatus,
			})
		}
		runtime.KeepAlive(buf)
		return out, nil
	}
	return nil, errors.New("GetAdaptersAddresses: buffer overflow")
}
