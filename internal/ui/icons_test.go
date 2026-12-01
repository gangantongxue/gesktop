package desktopui

import (
	"testing"

	"gesktop/internal/sysinfo"

	"github.com/egoist/mygo/ui"
)

func TestWiFiIconLevels(t *testing.T) {
	tests := []struct {
		signal int
		want   *ui.SVG
	}{
		{signal: 0, want: iconWiFi1},
		{signal: 25, want: iconWiFi1},
		{signal: 26, want: iconWiFi2},
		{signal: 50, want: iconWiFi2},
		{signal: 51, want: iconWiFi3},
		{signal: 75, want: iconWiFi3},
		{signal: 76, want: iconWiFi4},
		{signal: 100, want: iconWiFi4},
	}
	for _, tt := range tests {
		if got := wifiIcon(tt.signal); got != tt.want {
			t.Errorf("wifiIcon(%d) = %p, want %p", tt.signal, got, tt.want)
		}
	}
}

func TestVolumeIconLevels(t *testing.T) {
	tests := []struct {
		volume int
		muted  bool
		want   *ui.SVG
	}{
		{volume: 0, muted: false, want: iconVolMute},
		{volume: 20, muted: true, want: iconVolMute},
		{volume: 20, muted: false, want: iconVolLow},
		{volume: 33, muted: false, want: iconVolLow},
		{volume: 34, muted: false, want: iconVolMid},
		{volume: 66, muted: false, want: iconVolMid},
		{volume: 67, muted: false, want: iconVolHigh},
		{volume: 100, muted: false, want: iconVolHigh},
	}
	for _, tt := range tests {
		if got := volumeIcon(tt.volume, tt.muted); got != tt.want {
			t.Errorf("volumeIcon(%d, %v) = %p, want %p", tt.volume, tt.muted, got, tt.want)
		}
	}
}

func TestBatteryIconLevels(t *testing.T) {
	tests := []struct {
		percent  int
		charging bool
		want     *ui.SVG
	}{
		{percent: 0, want: iconBatteryEmpty},
		{percent: 1, want: iconBatteryLow},
		{percent: 33, want: iconBatteryLow},
		{percent: 34, want: iconBatteryMid},
		{percent: 66, want: iconBatteryMid},
		{percent: 67, want: iconBatteryFull},
		{percent: 100, want: iconBatteryFull},
		{percent: 0, charging: true, want: iconBatteryChargingEmpty},
		{percent: 1, charging: true, want: iconBatteryChargingLow},
		{percent: 66, charging: true, want: iconBatteryChargingLow},
		{percent: 67, charging: true, want: iconBatteryChargingFull},
		{percent: 100, charging: true, want: iconBatteryChargingFull},
	}
	for _, tt := range tests {
		if got := batteryIcon(tt.percent, tt.charging); got != tt.want {
			t.Errorf("batteryIcon(%d, %v) = %p, want %p", tt.percent, tt.charging, got, tt.want)
		}
	}
}

func TestNetworkIconKinds(t *testing.T) {
	if got := networkIcon(sysinfo.Snapshot{}); got != iconNetworkOff {
		t.Errorf("no network icon = %p, want %p", got, iconNetworkOff)
	}
	if got := networkIcon(sysinfo.Snapshot{NetworkUp: true, NetworkKind: sysinfo.NetworkEthernet}); got != iconEthernet {
		t.Errorf("ethernet icon = %p, want %p", got, iconEthernet)
	}
	if got := networkIcon(sysinfo.Snapshot{NetworkUp: true, NetworkKind: sysinfo.NetworkWiFi, WiFiSignal: 80}); got != iconWiFi4 {
		t.Errorf("wifi icon = %p, want %p", got, iconWiFi4)
	}
}
