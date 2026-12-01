//go:build windows

package netinfo

import (
	"encoding/xml"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wlanOpcodeRadioState        = 4
	wlanOpcodeCurrentConnection = 7
	wlanConnectionModeProfile   = 0
	wlanBssTypeInfrastructure   = 1
	wlanInterfaceStateConnected = 1
	wlanProfileUser             = 0x00000002
	wlanAvailableConnected      = 0x00000001
	wlanAvailableHasProfile     = 0x00000002
)

var (
	wlanapi = windows.NewLazySystemDLL("wlanapi.dll")

	procWlanOpenHandle              = wlanapi.NewProc("WlanOpenHandle")
	procWlanCloseHandle             = wlanapi.NewProc("WlanCloseHandle")
	procWlanEnumInterfaces          = wlanapi.NewProc("WlanEnumInterfaces")
	procWlanQueryInterface          = wlanapi.NewProc("WlanQueryInterface")
	procWlanFreeMemory              = wlanapi.NewProc("WlanFreeMemory")
	procWlanScan                    = wlanapi.NewProc("WlanScan")
	procWlanGetAvailableNetworkList = wlanapi.NewProc("WlanGetAvailableNetworkList")
	procWlanSetProfile              = wlanapi.NewProc("WlanSetProfile")
	procWlanConnect                 = wlanapi.NewProc("WlanConnect")
	procWlanDisconnect              = wlanapi.NewProc("WlanDisconnect")
	procWlanRegisterNotification    = wlanapi.NewProc("WlanRegisterNotification")
)

const (
	wlanNotificationSourceACM = 0x00000008
	wlanNotificationSourceMSM = 0x00000010
)

type dot11SSID struct {
	Length uint32
	SSID   [32]byte
}

type wlanInterfaceInfo struct {
	GUID        windows.GUID
	Description [256]uint16
	State       uint32
}

type wlanInterfaceInfoList struct {
	NumberOfItems uint32
	Index         uint32
	InterfaceInfo [1]wlanInterfaceInfo
}

type wlanPhyRadioState struct {
	PhyIndex uint32
	Software uint32
	Hardware uint32
}

type wlanRadioState struct {
	NumberOfPhys uint32
	PhyState     [64]wlanPhyRadioState
}

type wlanAssociationAttributes struct {
	SSID          dot11SSID
	BssType       uint32
	Bssid         [6]byte
	_             [2]byte
	PhyType       uint32
	PhyIndex      uint32
	SignalQuality uint32
	RxRate        uint32
	TxRate        uint32
}

type wlanSecurityAttributes struct {
	SecurityEnabled int32
	OneXEnabled     int32
	AuthAlgorithm   uint32
	CipherAlgorithm uint32
}

type wlanConnectionAttributes struct {
	State          uint32
	ConnectionMode uint32
	ProfileName    [256]uint16
	Association    wlanAssociationAttributes
	Security       wlanSecurityAttributes
}

type wlanAvailableNetwork struct {
	ProfileName          [256]uint16
	SSID                 dot11SSID
	BssType              uint32
	NumberOfBssids       uint32
	NetworkConnectable   int32
	NotConnectableReason uint32
	NumberOfPhyTypes     uint32
	PhyTypes             [8]uint32
	MorePhyTypes         int32
	SignalQuality        uint32
	SecurityEnabled      int32
	DefaultAuth          uint32
	DefaultCipher        uint32
	Flags                uint32
	Reserved             uint32
}

type wlanAvailableNetworkList struct {
	NumberOfItems uint32
	Index         uint32
	Network       [1]wlanAvailableNetwork
}

type wlanConnectionParameters struct {
	ConnectionMode   uint32
	ProfileName      *uint16
	Dot11Ssid        *dot11SSID
	DesiredBssidList unsafe.Pointer
	BssType          uint32
	Flags            uint32
}

type wlanClient struct {
	handle uintptr
}

func openWLAN() (*wlanClient, error) {
	var handle uintptr
	var negotiated uint32
	r0, _, _ := procWlanOpenHandle.Call(2, 0, uintptr(unsafe.Pointer(&negotiated)), uintptr(unsafe.Pointer(&handle)))
	if r0 != 0 || handle == 0 {
		return nil, fmt.Errorf("WlanOpenHandle: %w", syscall.Errno(r0))
	}
	return &wlanClient{handle: handle}, nil
}

func (c *wlanClient) close() {
	if c != nil && c.handle != 0 {
		procWlanCloseHandle.Call(c.handle, 0)
		c.handle = 0
	}
}

func (c *wlanClient) interfaces() ([]wlanInterfaceInfo, error) {
	var list *wlanInterfaceInfoList
	r0, _, _ := procWlanEnumInterfaces.Call(c.handle, 0, uintptr(unsafe.Pointer(&list)))
	if r0 != 0 {
		return nil, fmt.Errorf("WlanEnumInterfaces: %w", syscall.Errno(r0))
	}
	if list == nil {
		return nil, nil
	}
	defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(list)))
	n := int(list.NumberOfItems)
	if n <= 0 {
		return nil, nil
	}
	items := unsafe.Slice(&list.InterfaceInfo[0], n)
	return slices.Clone(items), nil
}

func (c *wlanClient) query(guid *windows.GUID, opcode uint32) (unsafe.Pointer, uint32, error) {
	var size uint32
	var data unsafe.Pointer
	var valueType uint32
	r0, _, _ := procWlanQueryInterface.Call(
		c.handle,
		uintptr(unsafe.Pointer(guid)),
		uintptr(opcode),
		0,
		uintptr(unsafe.Pointer(&size)),
		uintptr(unsafe.Pointer(&data)),
		uintptr(unsafe.Pointer(&valueType)),
	)
	if r0 != 0 {
		return nil, 0, syscall.Errno(r0)
	}
	return data, size, nil
}

func (c *wlanClient) radioOn(guid *windows.GUID) bool {
	data, size, err := c.query(guid, wlanOpcodeRadioState)
	if err != nil {
		// 查询失败时按可用处理，避免把正常网卡误显示为关闭。
		return true
	}
	defer procWlanFreeMemory.Call(uintptr(data))
	if data == nil || size < 4 {
		return true
	}
	state := (*wlanRadioState)(data)
	n := min(int(state.NumberOfPhys), len(state.PhyState))
	if n <= 0 {
		return true
	}
	anyOn := false
	allOff := true
	for i := range n {
		switch state.PhyState[i].Software {
		case 1:
			anyOn = true
			allOff = false
		case 2:
			// 软件无线电明确关闭。
		default:
			allOff = false
		}
	}
	if anyOn {
		return true
	}
	return !allOff
}

func (c *wlanClient) currentConnection(guid *windows.GUID) (string, int, bool) {
	data, _, err := c.query(guid, wlanOpcodeCurrentConnection)
	if err != nil || data == nil {
		return "", 0, false
	}
	defer procWlanFreeMemory.Call(uintptr(data))
	attrs := (*wlanConnectionAttributes)(data)
	if attrs.State != wlanInterfaceStateConnected {
		return "", 0, false
	}
	return ssidString(attrs.Association.SSID), int(min(attrs.Association.SignalQuality, 100)), true
}

func (c *wlanClient) scan(guid *windows.GUID) error {
	r0, _, _ := procWlanScan.Call(c.handle, uintptr(unsafe.Pointer(guid)), 0, 0, 0)
	if r0 != 0 {
		return syscall.Errno(r0)
	}
	return nil
}

func (c *wlanClient) availableNetworks(guid *windows.GUID) ([]Network, error) {
	var list *wlanAvailableNetworkList
	r0, _, _ := procWlanGetAvailableNetworkList.Call(
		c.handle,
		uintptr(unsafe.Pointer(guid)),
		0,
		0,
		uintptr(unsafe.Pointer(&list)),
	)
	if r0 != 0 {
		return nil, syscall.Errno(r0)
	}
	if list == nil {
		return nil, nil
	}
	defer procWlanFreeMemory.Call(uintptr(unsafe.Pointer(list)))
	n := int(list.NumberOfItems)
	if n <= 0 {
		return nil, nil
	}
	items := unsafe.Slice(&list.Network[0], n)
	bySSID := make(map[string]Network, n)
	for _, item := range items {
		ssid := ssidString(item.SSID)
		if ssid == "" || item.BssType != wlanBssTypeInfrastructure {
			continue
		}
		next := Network{
			SSID:         ssid,
			Signal:       int(min(item.SignalQuality, 100)),
			Secure:       item.SecurityEnabled != 0,
			ProfileKnown: item.Flags&wlanAvailableHasProfile != 0,
			Connected:    item.Flags&wlanAvailableConnected != 0,
			Auth:         item.DefaultAuth,
			Cipher:       item.DefaultCipher,
		}
		if old, ok := bySSID[ssid]; !ok || next.Signal > old.Signal {
			if ok {
				next.ProfileKnown = next.ProfileKnown || old.ProfileKnown
				next.Connected = next.Connected || old.Connected
			}
			bySSID[ssid] = next
		}
	}
	out := make([]Network, 0, len(bySSID))
	for _, n := range bySSID {
		out = append(out, n)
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
	return out, nil
}

func (c *wlanClient) connect(guid *windows.GUID, profile string) error {
	name, err := windows.UTF16PtrFromString(profile)
	if err != nil {
		return err
	}
	params := wlanConnectionParameters{
		ConnectionMode: wlanConnectionModeProfile,
		ProfileName:    name,
		BssType:        wlanBssTypeInfrastructure,
	}
	r0, _, _ := procWlanConnect.Call(
		c.handle,
		uintptr(unsafe.Pointer(guid)),
		uintptr(unsafe.Pointer(&params)),
		0,
	)
	runtime.KeepAlive(name)
	if r0 != 0 {
		return fmt.Errorf("WlanConnect: %w", syscall.Errno(r0))
	}
	return nil
}

func (c *wlanClient) disconnect(guid *windows.GUID) error {
	r0, _, _ := procWlanDisconnect.Call(c.handle, uintptr(unsafe.Pointer(guid)), 0)
	if r0 != 0 {
		return syscall.Errno(r0)
	}
	return nil
}

func (c *wlanClient) setProfile(guid *windows.GUID, ssid, password string, network Network) error {
	xml, err := profileXML(ssid, password, network)
	if err != nil {
		return err
	}
	xmlPtr, err := windows.UTF16PtrFromString(xml)
	if err != nil {
		return err
	}
	namePtr, err := windows.UTF16PtrFromString(ssid)
	if err != nil {
		return err
	}
	var reason uint32
	r0, _, _ := procWlanSetProfile.Call(
		c.handle,
		uintptr(unsafe.Pointer(guid)),
		wlanProfileUser,
		uintptr(unsafe.Pointer(xmlPtr)),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		uintptr(unsafe.Pointer(&reason)),
	)
	runtime.KeepAlive(xmlPtr)
	runtime.KeepAlive(namePtr)
	if r0 != 0 {
		return fmt.Errorf("WlanSetProfile 失败（reason %d）: %w", reason, syscall.Errno(r0))
	}
	return nil
}

func profileXML(ssid, password string, network Network) (string, error) {
	if network.Enterprise() {
		return "", errors.New("企业网络请在设置中连接")
	}
	auth, encryption := "open", "none"
	if network.Secure {
		switch network.Auth {
		case 9: // WPA3-SAE
			auth, encryption = "WPA3SAE", "AES"
		case 4: // WPA-PSK
			auth, encryption = "WPAPSK", "TKIP"
		default: // WPA2-PSK，覆盖未知的个人网络
			auth, encryption = "WPA2PSK", "AES"
		}
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>`)
	b.WriteString(`<WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1">`)
	b.WriteString(`<name>`)
	escapeXML(&b, ssid)
	b.WriteString(`</name><SSIDConfig><SSID><name>`)
	escapeXML(&b, ssid)
	b.WriteString(`</name></SSID></SSIDConfig>`)
	b.WriteString(`<connectionType>ESS</connectionType><connectionMode>auto</connectionMode>`)
	b.WriteString(`<MSM><security><authEncryption><authentication>`)
	b.WriteString(auth)
	b.WriteString(`</authentication><encryption>`)
	b.WriteString(encryption)
	b.WriteString(`</encryption><useOneX>false</useOneX></authEncryption>`)
	if network.Secure && password != "" {
		b.WriteString(`<sharedKey><keyType>passPhrase</keyType><protected>false</protected><keyMaterial>`)
		escapeXML(&b, password)
		b.WriteString(`</keyMaterial></sharedKey>`)
	}
	b.WriteString(`</security></MSM></WLANProfile>`)
	return b.String(), nil
}

func escapeXML(b *strings.Builder, s string) {
	_ = xml.EscapeText(b, []byte(s))
}

func ssidString(s dot11SSID) string {
	n := min(int(s.Length), len(s.SSID))
	if n <= 0 {
		return ""
	}
	return string(s.SSID[:n])
}

// waitConnected 等待指定 SSID 连接成功。调用方应在 goroutine 中运行。
func (c *wlanClient) waitConnected(guid *windows.GUID, ssid string) error {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if got, _, ok := c.currentConnection(guid); ok && got == ssid {
			return nil
		}
		time.Sleep(400 * time.Millisecond)
	}
	return errors.New("连接超时，请检查密码或信号")
}
