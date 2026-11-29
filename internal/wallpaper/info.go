// Package wallpaper 读取并应用 Windows 当前桌面背景。
// 只提供同步的 Refresh/Current：应用启动读取一次，之后由用户手动刷新。
package wallpaper

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
)

// Mode 是 Windows 背景的设置方式。
type Mode uint8

const (
	ModePicture Mode = iota
	ModeSolid
	ModeSlideshow
	ModeSpotlight
)

// Style 是 Windows 图片的摆放方式。
type Style uint8

const (
	StyleCenter Style = iota
	StyleStretch
	StyleFit
	StyleFill
	StyleSpan
	StyleTile
)

// RGB 是 HKCU\Control Panel\Colors\Background 中的纯色。
type RGB struct{ R, G, B uint8 }

// settings 是注册表读取的原始值，各字段缺失时使用零值。
type settings struct {
	wallpaper      string
	style          string
	tile           string
	background     string
	backgroundType uint32
	transcoded     []byte
}

// Info 是从系统设置解析出的背景描述。
type Info struct {
	Mode  Mode
	Path  string
	Style Style
	Color RGB
}

// modeFromType 对应 Explorer\Wallpapers\BackgroundType 的取值。
func modeFromType(v uint32) Mode {
	switch v {
	case 1:
		return ModeSolid
	case 2:
		return ModeSlideshow
	case 3:
		return ModeSpotlight
	default:
		return ModePicture
	}
}

// parseStyle 把 WallpaperStyle 与 TileWallpaper 映射为项目内的摆放方式。
// 未知取值按 Windows 默认的「填充」处理。
func parseStyle(wallpaperStyle, tileWallpaper string) Style {
	if strings.TrimSpace(tileWallpaper) == "1" {
		return StyleTile
	}
	switch strings.TrimSpace(wallpaperStyle) {
	case "0":
		return StyleCenter
	case "2":
		return StyleStretch
	case "6":
		return StyleFit
	case "22":
		return StyleSpan
	default:
		return StyleFill
	}
}

// parseColor 解析 "R G B" 形式的颜色字符串。
func parseColor(s string) (RGB, bool) {
	parts := strings.Fields(s)
	if len(parts) != 3 {
		return RGB{}, false
	}
	c := RGB{}
	dst := [3]*uint8{&c.R, &c.G, &c.B}
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > 255 {
			return RGB{}, false
		}
		*dst[i] = uint8(n)
	}
	return c, true
}

// decodeTranscodedPath 从 TranscodedImageCache 中取出系统正在使用的图片路径。
// 该 REG_BINARY 的前 24 字节是头部，路径从偏移 24 起以 UTF-16LE 保存。
// 幻灯片和聚焦模式下 WallPaper 不一定指向当前图片，这里才是实际显示的图。
func decodeTranscodedPath(data []byte) string {
	const offset = 24
	if len(data) <= offset {
		return ""
	}
	data = data[offset:]
	if len(data)%2 != 0 {
		data = data[:len(data)-1]
	}
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i < len(data); i += 2 {
		u := binary.LittleEndian.Uint16(data[i:])
		if u == 0 {
			break
		}
		units = append(units, u)
	}
	return strings.TrimSpace(string(utf16.Decode(units)))
}

// cachedWallpaperPath 是 Windows 为桌面生成的转码图，通常是 JPEG。
func cachedWallpaperPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Microsoft", "Windows", "Themes", "TranscodedWallpaper")
}

// resolve 按「系统实际使用的图 → 注册表路径 → 转码缓存 → 纯色」的顺序选择背景。
func resolve(s settings, cached string) Info {
	color, _ := parseColor(s.background)
	info := Info{Mode: modeFromType(s.backgroundType), Style: parseStyle(s.style, s.tile), Color: color}
	if info.Mode == ModeSolid {
		return info
	}

	path := decodeTranscodedPath(s.transcoded)
	if path == "" {
		path = s.wallpaper
	}
	if path == "" {
		path = cached
	}
	path = os.ExpandEnv(strings.TrimSpace(path))
	if path == "" {
		info.Mode = ModeSolid
		return info
	}
	info.Path = path
	return info
}
