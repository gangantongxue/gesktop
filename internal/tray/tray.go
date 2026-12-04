// Package tray 读取 Windows 任务栏通知区的托盘图标，供顶栏右侧展示。
//
// 数据来自 HKCU\Control Panel\NotifyIconSettings：每个子键是一个托盘图标，
// ExecutablePath 是宿主进程（可能带已知文件夹 GUID 前缀），IconSnapshot 是
// Windows 自己存下的 PNG，IsPromoted=1 表示用户把图标设成常驻通知区。
// 注册表条目不会随进程退出自动删除，所以 List 还会用运行进程表把陈旧项滤掉。
package tray

import (
	"bytes"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// maxIconSide 是解码后图标的最长边上限。托盘快照从 16 到 257 像素不等，
// 统一压到 48 足够顶栏 17 DIP 在两倍屏上画清楚，也不会因为一张 257x256
// 的图一直占着内存。
const maxIconSide = 48

// Item 是一个托盘溢出图标。
type Item struct {
	// ID 是注册表子键名，跨重启稳定，用作图标缓存的键。
	ID string
	// Path 是宿主进程的完整路径，已知文件夹 GUID 前缀已还原。
	Path string
	// Exe 是宿主进程的文件名（小写），配置里的匹配模式对它生效。
	Exe string
	// Tooltip 是托盘图标的提示文本。
	Tooltip string
	// Promoted 表示 Windows 把这个图标设为常驻通知区（IsPromoted=1），
	// 顶栏据此默认直接显示，与用户在 Windows 里看到的保持一致。
	Promoted bool
	// PNG 是 Windows 存的图标快照，可能为空。
	PNG []byte
	// Icon 是解码后的位图，由 Decode 填充。
	Icon *ui.Bitmap
}

// Label 返回菜单与提示里显示的名字：优先用提示文本，否则用进程名。
func (it Item) Label() string {
	if t := strings.TrimSpace(it.Tooltip); t != "" {
		return t
	}
	return it.Exe
}

// MatchAny 报告 patterns 里是否有能匹配这条图标的模式。
func (it Item) MatchAny(patterns []string) bool {
	for _, p := range patterns {
		if Match(p, it.Exe) || Match(p, it.Path) {
			return true
		}
	}
	return false
}

// Match 让模式匹配名字：* 匹配任意串，其余字符逐个相等，大小写不敏感。
// 没有 * 时是全等，因此也能写完整路径。
func Match(pattern, name string) bool {
	pattern = strings.ToLower(strings.TrimSpace(pattern))
	name = strings.ToLower(name)
	if pattern == "" {
		return false
	}
	if !strings.Contains(pattern, "*") {
		return pattern == name
	}
	parts := strings.Split(pattern, "*")
	if !strings.HasPrefix(name, parts[0]) {
		return false
	}
	name = name[len(parts[0]):]
	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(name, mid)
		if i < 0 {
			return false
		}
		name = name[i+len(mid):]
	}
	return strings.HasSuffix(name, parts[len(parts)-1])
}

// dedupe 合并同一个图标的重复注册表项。Windows 会为同一个应用保留多条
// 记录，例如 NVIDIA 的两个容器进程都显示为“NVIDIA 设置”；同一个 exe 也可能
// 写出多份空白提示的条目。名字优先、没名字按 exe 合并，常驻项优先保留。
func dedupe(items []Item) []Item {
	seen := make(map[string]int, len(items))
	out := make([]Item, 0, len(items))
	for _, it := range items {
		key := strings.ToLower(strings.TrimSpace(it.Label()))
		if key == "" {
			key = "exe:" + it.Exe
		} else {
			key = "label:" + key
		}
		if i, ok := seen[key]; ok {
			if it.Promoted && !out[i].Promoted {
				out[i] = it
			}
			continue
		}
		seen[key] = len(out)
		out = append(out, it)
	}
	return out
}

// cachedIcon 记住某个 ID 解出来的位图和它来自哪份 PNG，
// 图标换了图能靠字节对比发现并重解。
type cachedIcon struct {
	png []byte
	bmp *ui.Bitmap
}

// iconCache 只在主线程读写：Decode 由主线程调用。
var iconCache = map[string]cachedIcon{}

// Decode 把 PNG 解成位图并缓存，缺失时回退到 Shell.FileIcon。
// 必须在主线程调用（FileIcon 会投递到主线程）。
func Decode(items []Item) {
	for i := range items {
		it := &items[i]
		if c, ok := iconCache[it.ID]; ok && bytes.Equal(c.png, it.PNG) {
			it.Icon = c.bmp
			continue
		}
		bmp := decode(it)
		if bmp == nil {
			// 取不到就不缓存，下一轮再试。
			continue
		}
		iconCache[it.ID] = cachedIcon{png: append([]byte(nil), it.PNG...), bmp: bmp}
		it.Icon = bmp
	}
}

func decode(it *Item) *ui.Bitmap {
	if len(it.PNG) > 0 {
		bmp, err := ui.DecodeBitmapScaled(it.PNG, maxIconSide)
		if err == nil {
			return bmp
		}
	}
	if it.Path == "" {
		return nil
	}
	// 快照缺失或解不开时用可执行文件自己的图标顶上，
	// 宁可图标不完全等同于托盘里画的那个，也好过留一个空位。
	png, err := mygo.Shell.FileIcon(it.Path, maxIconSide)
	if err != nil || len(png) == 0 {
		return nil
	}
	bmp, err := ui.DecodeBitmapScaled(png, maxIconSide)
	if err != nil {
		return nil
	}
	return bmp
}
