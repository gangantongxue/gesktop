package wallpaper

import (
	"cmp"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
)

// Snapshot 是当前要绘制的背景。Bitmap 为 nil 时绘制纯色。
type Snapshot struct {
	Bitmap *ui.Bitmap
	Fit    ui.Fit
	Tile   bool
	Color  ui.Color

	// release 跟踪「显示后释放 CPU 像素」的阶段，只在刷新产生新快照时重置。
	release atomic.Uint32
}

const (
	releaseNone uint32 = iota
	releasePending
	releaseDone
)

var (
	current atomic.Pointer[Snapshot]
	maxSide atomic.Int64
)

// Current 返回当前背景快照；Refresh 尚未成功时使用白色占位。
func Current() *Snapshot {
	if s := current.Load(); s != nil {
		return s
	}
	return &Snapshot{Color: ui.RGB(255, 255, 255)}
}

// SetMaxSide 设置背景缩略图最长边的像素上限；0 表示使用系统屏幕尺寸。
func SetMaxSide(n int) { maxSide.Store(int64(max(n, 0))) }

// targetMaxSide 优先使用显式上限，否则取主屏的物理像素尺寸。
func targetMaxSide() int {
	return int(cmp.Or(maxSide.Load(), int64(displayMaxSide())))
}

// Refresh 同步重新读取系统设置并发布新背景。
// 读取或解码失败时保留上一次成功的快照，避免界面退回纯白。
func Refresh() error {
	s, err := readSettings()
	if err != nil {
		slog.Warn("读取 Windows 背景设置失败", "err", err)
		return err
	}
	info := resolve(s, cachedWallpaperPath())
	snap, err := load(info)
	if err != nil {
		slog.Warn("加载桌面背景失败", "path", info.Path, "err", err)
		return err
	}
	current.Store(snap)
	return nil
}

// load 把设置转成可直接绘制的快照。
func load(info Info) (*Snapshot, error) {
	if info.Mode == ModeSolid || info.Path == "" {
		return &Snapshot{Color: ui.RGB(info.Color.R, info.Color.G, info.Color.B)}, nil
	}

	data, cached, err := prepareBackgroundData(info)
	if err != nil {
		return nil, err
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil, fmt.Errorf("解码背景缩略图: %w", err)
	}

	snap := &Snapshot{Bitmap: bitmap}
	if cached {
		// 系统转码图已经按屏幕合成，不再重复套用摆放方式。
		snap.Fit = ui.FillBox
		return snap, nil
	}
	snap.Fit = fitForStyle(info.Style)
	snap.Tile = info.Style == StyleTile
	return snap, nil
}

// prepareBackgroundData 优先压缩原图；原图不可用时回退到系统转码图。
func prepareBackgroundData(info Info) ([]byte, bool, error) {
	side := targetMaxSide()
	data, err := prepareJPEG(info.Path, side, info.Style)
	if err == nil {
		return data, false, nil
	}

	cached := cachedWallpaperPath()
	if cached == "" || cached == info.Path {
		return nil, false, err
	}
	fallback, fallbackErr := prepareJPEG(cached, side, info.Style)
	if fallbackErr != nil {
		return nil, false, fmt.Errorf("%w；回退 %q 失败: %v", err, cached, fallbackErr)
	}
	return fallback, true, nil
}

// ScheduleRelease 请求在下一帧释放 CPU 像素；GPU 纹理会继续保留。
// 必须在图片至少显示过一帧后调用，因此通过 c.After 排到下一帧。
func (s *Snapshot) ScheduleRelease(c *ui.Context) {
	if s == nil || s.Bitmap == nil || c == nil {
		return
	}
	if s.release.CompareAndSwap(releaseNone, releasePending) {
		c.After(time.Millisecond)
	}
}

// ReleaseIfScheduled 在已绘制的帧之后丢弃 CPU 像素，交由 GC 回收。
func (s *Snapshot) ReleaseIfScheduled() {
	if s == nil || s.Bitmap == nil {
		return
	}
	if s.release.CompareAndSwap(releasePending, releaseDone) {
		s.Bitmap.ReleasePixels()
	}
}

// fitForStyle 把 Windows 的摆放方式映射为 mygo 的 Fit。
func fitForStyle(s Style) ui.Fit {
	switch s {
	case StyleCenter:
		return ui.NaturalSize
	case StyleStretch:
		return ui.FillBox
	case StyleFit:
		return ui.Contain
	default:
		// Fill、Span 和 Tile 都用 Cover；Tile 由 Tile 字段单独处理。
		return ui.Cover
	}
}
