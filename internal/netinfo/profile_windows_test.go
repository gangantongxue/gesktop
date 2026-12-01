//go:build windows

package netinfo

import (
	"strings"
	"testing"
)

func TestProfileXML(t *testing.T) {
	tests := []struct {
		name     string
		network  Network
		wantAuth string
		wantEnc  string
	}{
		{"open", Network{}, "open", "none"},
		{"wpa2", Network{Secure: true, Auth: 7}, "WPA2PSK", "AES"},
		{"wpa3", Network{Secure: true, Auth: 9}, "WPA3SAE", "AES"},
		{"wpa", Network{Secure: true, Auth: 4}, "WPAPSK", "TKIP"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			xml, err := profileXML("SSID & <test>", "p&ss", tt.network)
			if err != nil {
				t.Fatalf("profileXML: %v", err)
			}
			for _, want := range []string{
				"<authentication>" + tt.wantAuth + "</authentication>",
				"<encryption>" + tt.wantEnc + "</encryption>",
				"SSID &amp; &lt;test&gt;",
			} {
				if !strings.Contains(xml, want) {
					t.Errorf("profile XML missing %q:\n%s", want, xml)
				}
			}
		})
	}
}

func TestProfileXMLError(t *testing.T) {
	_, err := profileXML("enterprise", "", Network{Secure: true, Auth: 6})
	if err == nil {
		t.Fatal("expected enterprise network to be rejected")
	}
}
