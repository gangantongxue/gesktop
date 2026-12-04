// Package dock 保存下方 Dock 的持久化配置与共享布局常量。
package dock

import (
	"encoding/json/v2"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ConfigVersion 是 dock.json 的结构版本；版本不匹配时回退默认值。
const ConfigVersion = 1

// 布局常量同时被 desktop 窗口与 ui 视图使用，集中在这里避免两边漂移。
const (
	// IconSizeDIP 是图标的基础边长。
	IconSizeDIP = 48
	// HeightDIP 是 Dock 玻璃表面的高度。
	HeightDIP = 72
	// WindowHeadroomDIP 是玻璃表面上方的透明余量，给悬停放大留出空间。
	WindowHeadroomDIP = 20
	// RadiusDIP 是 Dock 玻璃圆角。
	RadiusDIP = 16
	// PaddingXDIP 是左右内边距。
	PaddingXDIP = 12
	// GapDIP 是图标之间的间距。
	GapDIP = 8
	// DividerWidthDIP 是常驻区与运行区分割线的宽度。
	DividerWidthDIP = 1
	// BottomMarginDIP 是玻璃表面底边到屏幕底边的距离。
	BottomMarginDIP = 12
	// HoverMaxScale 是悬停图标的最大缩放比例，约等于 64/48。
	HoverMaxScale = 64.0 / IconSizeDIP
)

// PinnedApp 是一个常驻图标。Path 是可执行文件路径；打包应用用 AUMID。
type PinnedApp struct {
	Path  string `json:"path"`
	AUMID string `json:"aumid,omitempty"`
	Name  string `json:"name"`
}

// ID 返回常驻项在正在运行应用列表里的分组键。
func (p PinnedApp) ID() string {
	if aumid := strings.TrimSpace(p.AUMID); aumid != "" {
		return "aumid:" + strings.ToLower(aumid)
	}
	return PathID(p.Path)
}

// PathID 把路径规范成小写分组键；空路径返回空字符串。
func PathID(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	return "path:" + strings.ToLower(filepath.Clean(path))
}

// Config 是 %APPDATA%\gesktop\dock.json 的内容。
type Config struct {
	Version int         `json:"version"`
	Enabled bool        `json:"enabled"`
	Pinned  []PinnedApp `json:"pinned"`
	// Order 保存运行中应用的显示顺序，键由正在运行的应用 ID 组成。
	Order []string `json:"order"`
}

// Default 返回开箱即用的 Dock 配置：默认显示，不预置常驻应用。
func Default() Config {
	return Config{Version: ConfigVersion, Enabled: true}
}

// Load 从 dataDir/dock.json 读取配置。文件不存在、损坏或版本不匹配时返回默认值。
func Load(dataDir string) Config {
	cfg := Default()
	if dataDir == "" {
		return cfg
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "dock.json"))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("read dock config", "err", err)
		}
		return cfg
	}
	var stored Config
	if err := json.Unmarshal(data, &stored); err != nil {
		slog.Warn("parse dock config", "err", err)
		return cfg
	}
	if stored.Version != ConfigVersion {
		slog.Warn("dock config version mismatch, using defaults", "got", stored.Version, "want", ConfigVersion)
		return cfg
	}
	return Normalize(stored)
}

// Save 把配置写入 dataDir/dock.json。
func Save(dataDir string, cfg Config) error {
	if dataDir == "" {
		return nil
	}
	cfg.Version = ConfigVersion
	cfg = Normalize(cfg)
	data, err := json.Marshal(&cfg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, "dock.json"), append(data, '\n'), 0o600)
}

// Normalize 清理空项、大小写重复项，并保留用户顺序。
func Normalize(cfg Config) Config {
	cfg.Version = ConfigVersion
	cfg.Pinned = normalizePinned(cfg.Pinned)
	cfg.Order = normalizeIDs(cfg.Order)
	return cfg
}

func normalizePinned(in []PinnedApp) []PinnedApp {
	out := make([]PinnedApp, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, pin := range in {
		pin.Path = strings.TrimSpace(pin.Path)
		pin.AUMID = strings.TrimSpace(pin.AUMID)
		pin.Name = strings.TrimSpace(pin.Name)
		if pin.Path == "" && pin.AUMID == "" {
			continue
		}
		id := pin.ID()
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if pin.Name == "" {
			pin.Name = fallbackName(pin)
		}
		out = append(out, pin)
	}
	return out
}

func normalizeID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

func normalizeIDs(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, id := range in {
		id = normalizeID(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func fallbackName(pin PinnedApp) string {
	if pin.AUMID != "" {
		return pin.AUMID
	}
	base := filepath.Base(pin.Path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// PinnedIndex 返回路径或 AUMID 匹配的常驻项下标，未找到返回 -1。
func (c Config) PinnedIndex(path, aumid string) int {
	want := PinnedApp{Path: path, AUMID: aumid}.ID()
	if want == "" {
		return -1
	}
	for i, pin := range c.Pinned {
		if pin.ID() == want {
			return i
		}
	}
	return -1
}

// SetPinned 添加或移除常驻项，返回是否发生变化。
func (c *Config) SetPinned(pin PinnedApp, pinned bool) bool {
	if c == nil {
		return false
	}
	if pin.AUMID == "" {
		pin.AUMID = ""
	}
	idx := c.PinnedIndex(pin.Path, pin.AUMID)
	if pinned {
		if idx >= 0 {
			return false
		}
		if pin.Name == "" {
			pin.Name = fallbackName(pin)
		}
		c.Pinned = append(c.Pinned, pin)
		return true
	}
	if idx < 0 {
		return false
	}
	c.Pinned = slices.Delete(c.Pinned, idx, idx+1)
	return true
}

// MovePinned 把 source 移到 target 之前；target 为空或找不到时移到末尾。
// source 已在列表里就移动它，不在就插入（跨分区拖拽用）。
func (c *Config) MovePinned(sourceID, targetID string) bool {
	if c == nil {
		return false
	}
	sourceID, targetID = normalizeID(sourceID), normalizeID(targetID)
	if sourceID == "" {
		return false
	}
	before := slices.Clone(c.Pinned)
	src := slices.IndexFunc(before, func(p PinnedApp) bool { return p.ID() == sourceID })
	if src < 0 {
		return false
	}
	rest := slices.DeleteFunc(slices.Clone(before), func(p PinnedApp) bool {
		return p.ID() == sourceID
	})
	dst := len(rest)
	if targetID != "" && targetID != sourceID {
		if i := slices.IndexFunc(rest, func(p PinnedApp) bool { return p.ID() == targetID }); i >= 0 {
			dst = i
		}
	}
	next := make([]PinnedApp, 0, len(rest)+1)
	next = append(next, rest[:dst]...)
	next = append(next, before[src])
	next = append(next, rest[dst:]...)
	if slices.EqualFunc(before, next, func(a, b PinnedApp) bool { return a.ID() == b.ID() }) {
		return false
	}
	c.Pinned = next
	return true
}

// SetRunningOrder 用新的运行顺序覆盖 Order，返回是否变化。
func (c *Config) SetRunningOrder(order []string) bool {
	if c == nil {
		return false
	}
	order = normalizeIDs(order)
	if slices.Equal(c.Order, order) {
		return false
	}
	c.Order = order
	return true
}

// MoveRunning 把 source 移到 target 之前；targetID 为空表示移到末尾。
// source 不在顺序里就插入（从常驻区拖过来的应用）。
func (c *Config) MoveRunning(sourceID, targetID string) bool {
	if c == nil {
		return false
	}
	sourceID, targetID = normalizeID(sourceID), normalizeID(targetID)
	if sourceID == "" {
		return false
	}
	before := slices.Clone(c.Order)
	rest := slices.DeleteFunc(slices.Clone(c.Order), func(id string) bool { return id == sourceID })
	dst := len(rest)
	if targetID != "" && targetID != sourceID {
		if i := slices.Index(rest, targetID); i >= 0 {
			dst = i
		}
	}
	next := make([]string, 0, len(rest)+1)
	next = append(next, rest[:dst]...)
	next = append(next, sourceID)
	next = append(next, rest[dst:]...)
	if slices.Equal(before, next) {
		return false
	}
	c.Order = next
	return true
}

// DropRunning 把 id 从运行顺序里去掉，用于应用被拖成常驻项之后。
func (c *Config) DropRunning(id string) bool {
	if c == nil {
		return false
	}
	i := slices.Index(c.Order, normalizeID(id))
	if i < 0 {
		return false
	}
	c.Order = slices.Delete(c.Order, i, i+1)
	return true
}

// WindowWidth 返回包含所有图标与分割线的窗口宽度，单位 DIP。
// 只要有一个应用图标（常驻或运行中）就保留分割线，它同时是跨区拖拽的投放点。
func WindowWidth(pinned, running int) float32 {
	icons := pinned + running + 1 // 最右侧的回收站始终存在
	children := icons
	divider := float32(0)
	if pinned+running > 0 {
		children++
		divider = DividerWidthDIP
	}
	return PaddingXDIP*2 + float32(icons)*IconSizeDIP + float32(children-1)*GapDIP + divider
}

// Layout 返回每个图标中心相对 Dock 左边缘的 X，单位 DIP；顺序与窗口视图
// 一致：常驻区、运行区、回收站。分割线只占位不占下标。
// 收束点（吸入动画）和窗口宽度都由它推导，避免两处布局算法漂移。
func Layout(pinned, running int) []float32 {
	total := pinned + running + 1 // 回收站
	centers := make([]float32, 0, total)
	x := float32(PaddingXDIP)
	add := func(width float32, icon bool) {
		if icon {
			centers = append(centers, x+width/2)
		}
		x += width + GapDIP
	}
	for range pinned {
		add(IconSizeDIP, true)
	}
	// 单侧为空也保留分割线：它标记常驻/运行区的边界，并充当跨区拖拽的投放点。
	if pinned+running > 0 {
		add(DividerWidthDIP, false)
	}
	for range running {
		add(IconSizeDIP, true)
	}
	add(IconSizeDIP, true) // 回收站
	return centers
}
