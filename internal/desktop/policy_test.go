package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDecidePolicy(t *testing.T) {
	cfg := DefaultPolicyConfig()
	cfg.Games = []string{"game.exe"}
	cfg.Media = []string{"chrome.exe", "vlc.exe"}

	cases := []struct {
		name string
		info ForegroundInfo
		cfg  PolicyConfig
		want Policy
	}{
		{
			name: "own window",
			info: ForegroundInfo{CoversMonitor: true, Own: true},
			want: PolicyNormal,
		},
		{
			name: "ignored shell window",
			info: ForegroundInfo{CoversMonitor: true, Ignored: true},
			want: PolicyNormal,
		},
		{
			name: "not covering monitor",
			info: ForegroundInfo{ProcessName: "game.exe", HasCaption: false},
			want: PolicyNormal,
		},
		{
			name: "maximized window",
			info: ForegroundInfo{ProcessName: "game.exe", CoversMonitor: true, Zoomed: true},
			want: PolicyNormal,
		},
		{
			name: "d3d fullscreen wins even for own window",
			info: ForegroundInfo{QUNS: qunsRunningD3DFullScreen, Own: true},
			want: PolicyGameFullscreen,
		},
		{
			name: "game list",
			info: ForegroundInfo{ProcessName: "game.exe", CoversMonitor: true, HasCaption: true},
			want: PolicyGameFullscreen,
		},
		{
			name: "media list",
			info: ForegroundInfo{ProcessName: "chrome.exe", CoversMonitor: true},
			want: PolicyMediaFullscreen,
		},
		{
			name: "unknown without caption defaults to game",
			info: ForegroundInfo{ProcessName: "unknown.exe", CoversMonitor: true},
			want: PolicyGameFullscreen,
		},
		{
			name: "unknown with caption keeps top bar",
			info: ForegroundInfo{ProcessName: "unknown.exe", CoversMonitor: true, HasCaption: true},
			want: PolicyMediaFullscreen,
		},
		{
			name: "busy fullscreen without caption",
			info: ForegroundInfo{ProcessName: "unknown.exe", CoversMonitor: true, QUNS: qunsBusy},
			want: PolicyGameFullscreen,
		},
		{
			name: "presentation with caption",
			info: ForegroundInfo{ProcessName: "powerpnt.exe", CoversMonitor: true, QUNS: qunsPresentationMode, HasCaption: true},
			want: PolicyMediaFullscreen,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DecidePolicy(tc.info, cfg); got != tc.want {
				t.Fatalf("DecidePolicy = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDecidePolicyUnknownMedia(t *testing.T) {
	cfg := DefaultPolicyConfig()
	cfg.UnknownFullscreen = unknownFullscreenMedia
	info := ForegroundInfo{ProcessName: "unknown.exe", CoversMonitor: true}
	if got := DecidePolicy(info, cfg); got != PolicyMediaFullscreen {
		t.Fatalf("DecidePolicy = %s, want MediaFullscreen", got)
	}
}

func TestDecidePolicyAlwaysYield(t *testing.T) {
	cfg := DefaultPolicyConfig()
	cfg.AlwaysYieldOnFullscreen = true
	info := ForegroundInfo{ProcessName: "chrome.exe", CoversMonitor: true, HasCaption: true}
	if got := DecidePolicy(info, cfg); got != PolicyGameFullscreen {
		t.Fatalf("DecidePolicy = %s, want GameFullscreen", got)
	}
}

func TestMediaTopBarHidden(t *testing.T) {
	cfg := DefaultPolicyConfig()
	if cfg.MediaTopBarHidden() {
		t.Fatal("default mediaTopBar should keep the bar")
	}
	cfg.MediaTopBar = mediaTopBarAutoHide
	if !cfg.MediaTopBarHidden() {
		t.Fatal("mediaTopBar=autoHide should hide the bar")
	}
}

func TestNormalizePolicyConfig(t *testing.T) {
	cfg := normalizePolicyConfig(PolicyConfig{
		Games:             []string{`C:\Games\Foo.EXE`, "foo.exe", ""},
		Media:             []string{"Chrome.EXE"},
		UnknownFullscreen: "MEDIA",
		MediaTopBar:       "AUTOHIDE",
	})
	if len(cfg.Games) != 1 || cfg.Games[0] != "foo.exe" {
		t.Fatalf("games = %v", cfg.Games)
	}
	if len(cfg.Media) != 1 || cfg.Media[0] != "chrome.exe" {
		t.Fatalf("media = %v", cfg.Media)
	}
	if cfg.UnknownFullscreen != unknownFullscreenMedia {
		t.Fatalf("unknownFullscreen = %q", cfg.UnknownFullscreen)
	}
	if cfg.MediaTopBar != mediaTopBarAutoHide {
		t.Fatalf("mediaTopBar = %q", cfg.MediaTopBar)
	}
}

func TestLoadPolicyConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fullscreen-policy.json")
	cfg, err := LoadPolicyConfig(path)
	if err != nil {
		t.Fatalf("LoadPolicyConfig: %v", err)
	}
	if len(cfg.Media) == 0 {
		t.Fatal("default media list is empty")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("default policy file was not written: %v", err)
	}

	// 缺省 media 字段时保留默认名单。
	partial := filepath.Join(dir, "partial.json")
	if err := os.WriteFile(partial, []byte(`{"unknownFullscreen":"media"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadPolicyConfig(partial)
	if err != nil {
		t.Fatalf("LoadPolicyConfig partial: %v", err)
	}
	if len(cfg.Media) == 0 {
		t.Fatal("missing media field should keep defaults")
	}
	if cfg.UnknownFullscreen != unknownFullscreenMedia {
		t.Fatalf("unknownFullscreen = %q", cfg.UnknownFullscreen)
	}

	// 显式空数组表示用户要关闭默认媒体名单。
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte(`{"media":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadPolicyConfig(empty)
	if err != nil {
		t.Fatalf("LoadPolicyConfig empty: %v", err)
	}
	if len(cfg.Media) != 0 {
		t.Fatalf("explicit empty media list = %v", cfg.Media)
	}
}
