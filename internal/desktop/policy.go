package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Policy 是顶栏对前台全屏窗口的处理策略。
type Policy uint8

const (
	PolicyNormal Policy = iota
	PolicyMediaFullscreen
	PolicyGameFullscreen
)

func (p Policy) String() string {
	switch p {
	case PolicyMediaFullscreen:
		return "MediaFullscreen"
	case PolicyGameFullscreen:
		return "GameFullscreen"
	default:
		return "Normal"
	}
}

// SHQueryUserNotificationState 的取值；单独放在无平台约束文件，便于测试。
const (
	qunsNotPresent           = 1
	qunsBusy                 = 2
	qunsRunningD3DFullScreen = 3
	qunsPresentationMode     = 4
	qunsAcceptsNotifications = 5
	qunsQuietTime            = 6
	qunsApp                  = 7
)

const (
	unknownFullscreenGame  = "game"
	unknownFullscreenMedia = "media"

	mediaTopBarKeep     = "keep"
	mediaTopBarAutoHide = "autoHide"
)

// PolicyConfig 是 %APPDATA%\gesktop\fullscreen-policy.json 的内容。
type PolicyConfig struct {
	Games                   []string `json:"games"`
	Media                   []string `json:"media"`
	UnknownFullscreen       string   `json:"unknownFullscreen"`
	MediaTopBar             string   `json:"mediaTopBar"`
	AlwaysYieldOnFullscreen bool     `json:"alwaysYieldOnFullscreen"`
}

// DefaultPolicyConfig 返回文档推荐的保守默认值。
func DefaultPolicyConfig() PolicyConfig {
	return PolicyConfig{
		Games:             []string{},
		Media:             defaultMediaProcesses(),
		UnknownFullscreen: unknownFullscreenGame,
		MediaTopBar:       mediaTopBarKeep,
	}
}

func defaultMediaProcesses() []string {
	return []string{
		"chrome.exe",
		"msedge.exe",
		"firefox.exe",
		"opera.exe",
		"brave.exe",
		"vivaldi.exe",
		"vlc.exe",
		"mpv.exe",
		"PotPlayerMini64.exe",
		"PotPlayerMini.exe",
		"mpc-hc64.exe",
		"mpc-hc.exe",
		"mpc-be64.exe",
		"wmplayer.exe",
		"Video.UI.exe",
	}
}

// LoadPolicyConfig 读取配置；文件不存在时写入默认配置。
// 解析失败时返回默认配置和错误，调用方可以记录后继续运行。
func LoadPolicyConfig(path string) (PolicyConfig, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := DefaultPolicyConfig()
		if writeErr := writePolicyConfig(path, cfg); writeErr != nil {
			slog.Warn("write default fullscreen policy", "path", path, "err", writeErr)
		}
		return cfg, nil
	}
	if err != nil {
		return DefaultPolicyConfig(), fmt.Errorf("read fullscreen policy: %w", err)
	}
	var cfg PolicyConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultPolicyConfig(), fmt.Errorf("parse fullscreen policy: %w", err)
	}
	// 字段缺失时保留默认媒体名单；显式写 [] 才会清空。
	if cfg.Media == nil {
		cfg.Media = defaultMediaProcesses()
	}
	return normalizePolicyConfig(cfg), nil
}

func writePolicyConfig(path string, cfg PolicyConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func normalizePolicyConfig(cfg PolicyConfig) PolicyConfig {
	cfg.Games = normalizeProcessList(cfg.Games)
	cfg.Media = normalizeProcessList(cfg.Media)
	switch strings.ToLower(strings.TrimSpace(cfg.UnknownFullscreen)) {
	case unknownFullscreenMedia:
		cfg.UnknownFullscreen = unknownFullscreenMedia
	default:
		cfg.UnknownFullscreen = unknownFullscreenGame
	}
	switch strings.ToLower(strings.TrimSpace(cfg.MediaTopBar)) {
	case strings.ToLower(mediaTopBarAutoHide):
		cfg.MediaTopBar = mediaTopBarAutoHide
	default:
		cfg.MediaTopBar = mediaTopBarKeep
	}
	return cfg
}

func normalizeProcessList(names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.ToLower(strings.TrimSpace(name))
		if i := strings.LastIndexAny(name, `/\`); i >= 0 {
			name = name[i+1:]
		}
		if name == "" || slices.Contains(out, name) {
			continue
		}
		out = append(out, name)
	}
	return out
}

func matchProcess(process string, names []string) bool {
	process = strings.ToLower(process)
	return process != "" && slices.Contains(names, process)
}

// ForegroundInfo 是策略判定所需的、已从 Win32 取出的纯数据。
type ForegroundInfo struct {
	ProcessName   string
	QUNS          uint32
	CoversMonitor bool
	HasCaption    bool
	Zoomed        bool
	Own           bool
	Ignored       bool
}

// DecidePolicy 实现文档 6.3 的决策表。输入全部是普通数据，便于单元测试。
func DecidePolicy(info ForegroundInfo, cfg PolicyConfig) Policy {
	cfg = normalizePolicyConfig(cfg)
	if info.QUNS == qunsRunningD3DFullScreen {
		return PolicyGameFullscreen
	}
	if info.Own || info.Ignored {
		return PolicyNormal
	}
	if !info.CoversMonitor || info.Zoomed {
		return PolicyNormal
	}
	if cfg.AlwaysYieldOnFullscreen {
		return PolicyGameFullscreen
	}
	if matchProcess(info.ProcessName, cfg.Games) {
		return PolicyGameFullscreen
	}
	if matchProcess(info.ProcessName, cfg.Media) {
		return PolicyMediaFullscreen
	}
	if !info.HasCaption {
		if cfg.UnknownFullscreen == unknownFullscreenMedia {
			return PolicyMediaFullscreen
		}
		return PolicyGameFullscreen
	}
	return PolicyMediaFullscreen
}

// MediaTopBarHidden 报告视频全屏时是否按配置隐藏顶栏。
func (c PolicyConfig) MediaTopBarHidden() bool {
	return normalizePolicyConfig(c).MediaTopBar == mediaTopBarAutoHide
}
