// Package topbar 保存顶栏的持久化配置。
package topbar

import (
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
)

// ConfigVersion 是当前配置文件结构版本；读取时版本不匹配回退到默认值。
const ConfigVersion = 1

// Config 是顶栏的完整配置。
type Config struct {
	Version       int                 `json:"version"`
	Metrics       MetricsConfig       `json:"metrics"`
	Clock         ClockConfig         `json:"clock"`
	Tray          TrayConfig          `json:"tray"`
	QuickSettings QuickSettingsConfig `json:"quickSettings"`
}

// MetricsConfig 控制左侧性能指标的显示。
type MetricsConfig struct {
	CPU        bool `json:"cpu"`
	Memory     bool `json:"memory"`
	GPU        bool `json:"gpu"`
	IntervalMS int  `json:"intervalMS"`
}

// ClockConfig 控制中部日期时间的格式。
type ClockConfig struct {
	Format  string `json:"format"` // short / full
	Hour12  bool   `json:"hour12"`
	Seconds bool   `json:"seconds"`
	Weekday bool   `json:"weekday"`
}

// TrayConfig 控制系统托盘项的显示策略。
type TrayConfig struct {
	Enabled bool     `json:"enabled"`
	Pinned  []string `json:"pinned"`
	Hidden  []string `json:"hidden"`
	Off     []string `json:"off"`
}

// QuickSettingsConfig 控制快捷设置面板中的开关项。
type QuickSettingsConfig struct {
	Volume    bool `json:"volume"`
	WiFi      bool `json:"wifi"`
	Bluetooth bool `json:"bluetooth"`
	PowerMode bool `json:"powerMode"`
}

// Default 返回开箱即用的默认配置。
func Default() Config {
	return Config{
		Version: ConfigVersion,
		Metrics: MetricsConfig{
			CPU: true, Memory: true, GPU: true, IntervalMS: 1000,
		},
		Clock: ClockConfig{
			Format: "short", Hour12: false, Seconds: false, Weekday: true,
		},
		Tray: TrayConfig{
			Enabled: true,
			Hidden: []string{
				"SecurityHealthSystray.exe",
				"OneDrive.exe",
				"GameBar.exe",
				"XboxGameBarWidgets.exe",
				"nvcontainer.exe",
				"igfxTray.exe",
				"RtkAudUService64.exe",
				"steam.exe",
				"Dropbox.exe",
				"*Updater*.exe",
				"Adobe Desktop Service.exe",
			},
		},
		QuickSettings: QuickSettingsConfig{
			Volume:    true,
			WiFi:      true,
			Bluetooth: true,
			PowerMode: true,
		},
	}
}

// Load 从 dataDir/topbar.json 读取配置。文件不存在、损坏或版本不匹配时返回默认值。
func Load(dataDir string) Config {
	cfg := Default()
	if dataDir == "" {
		return cfg
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "topbar.json"))
	if err != nil {
		return cfg
	}
	var stored Config
	if err := json.Unmarshal(data, &stored); err != nil {
		slog.Warn("parse topbar config", "err", err)
		return cfg
	}
	if stored.Version != ConfigVersion {
		slog.Warn("topbar config version mismatch, using defaults", "got", stored.Version, "want", ConfigVersion)
		return cfg
	}
	return stored
}

// Save 把配置写入 dataDir/topbar.json。
func Save(dataDir string, cfg Config) error {
	if dataDir == "" {
		return nil
	}
	cfg.Version = ConfigVersion
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, "topbar.json"), data, 0o600)
}
