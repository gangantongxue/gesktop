package wallpaper

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"os"
	"slices"
	"sync"

	_ "golang.org/x/image/bmp"
	xdraw "golang.org/x/image/draw"
)

// maxCachedImages 限制进程内缓存的缩略图数量；手动刷新很少发生，8 张足够。
const maxCachedImages = 8

var (
	smallCacheMu sync.Mutex
	smallCache   = make(map[string][]byte)
	cacheOrder   []string
)

// cacheKey 把文件内容与显示尺寸一起作为缓存键，避免壁纸或样式变化后命中旧图。
func cacheKey(path string, maxSide int, style Style) string {
	stat, err := os.Stat(path)
	modTime, size := int64(0), int64(0)
	if err == nil {
		modTime, size = stat.ModTime().UnixNano(), stat.Size()
	}
	return fmt.Sprintf("%s|%d|%d|%d|%d", path, modTime, size, maxSide, style)
}

// cachedJPEG 命中缓存时把条目移到最近使用端。
func cachedJPEG(key string) ([]byte, bool) {
	smallCacheMu.Lock()
	defer smallCacheMu.Unlock()
	data, ok := smallCache[key]
	if !ok {
		return nil, false
	}
	if i := slices.Index(cacheOrder, key); i >= 0 {
		cacheOrder = slices.Delete(cacheOrder, i, i+1)
		cacheOrder = append(cacheOrder, key)
	}
	return data, true
}

// storeJPEG 保存屏幕尺寸的 JPEG；它比原图小几个数量级，可供 ReleasePixels 后重建。
func storeJPEG(key string, data []byte) {
	smallCacheMu.Lock()
	defer smallCacheMu.Unlock()
	if _, exists := smallCache[key]; exists {
		return
	}
	if len(cacheOrder) >= maxCachedImages {
		delete(smallCache, cacheOrder[0])
		cacheOrder = slices.Delete(cacheOrder, 0, 1)
	}
	smallCache[key] = data
	cacheOrder = append(cacheOrder, key)
}

// prepareJPEG 返回按屏幕尺寸缩小后的 JPEG 字节。
// 原图解码只是瞬时峰值，结束后由 GC 回收；缓存只保留压缩后的小图。
func prepareJPEG(path string, maxSide int, style Style) ([]byte, error) {
	key := cacheKey(path, maxSide, style)
	if data, ok := cachedJPEG(key); ok {
		return data, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取背景图片 %q: %w", path, err)
	}
	img, err := decodeOriented(data)
	if err != nil {
		return nil, fmt.Errorf("解码背景图片 %q: %w", path, err)
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, scaleToMaxSide(img, maxSide), &jpeg.Options{Quality: 88}); err != nil {
		return nil, fmt.Errorf("编码背景缩略图: %w", err)
	}
	out := buf.Bytes()
	storeJPEG(key, out)
	return out, nil
}

// scaleToMaxSide 按最长边等比缩小；maxSide 非正时不缩放。
func scaleToMaxSide(img image.Image, maxSide int) image.Image {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if maxSide <= 0 || (w <= maxSide && h <= maxSide) {
		return img
	}
	nw, nh := maxSide, maxSide
	if w > h {
		nh = max(h*maxSide/w, 1)
	} else {
		nw = max(w*maxSide/h, 1)
	}
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, bounds, xdraw.Src, nil)
	return out
}

// decodeOriented 按 EXIF 方向解码，和 mygo 自身解码图片的行为保持一致。
func decodeOriented(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return orientImage(img, exifOrientation(data)), nil
}

// orientImage 按照 EXIF Orientation 的 1–8 取值旋转或翻转图片。
func orientImage(img image.Image, orientation int) image.Image {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if orientation <= 1 {
		return img
	}
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	out := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch orientation {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			default:
				sx, sy = x, y
			}
			src := color.NRGBAModel.Convert(img.At(bounds.Min.X+sx, bounds.Min.Y+sy))
			out.SetNRGBA(x, y, src.(color.NRGBA))
		}
	}
	return out
}

// exifOrientation 读取 JPEG APP1 段中首个 IFD 的 Orientation 标签。
func exifOrientation(jpg []byte) int {
	if len(jpg) < 4 || jpg[0] != 0xff || jpg[1] != 0xd8 {
		return 0
	}
	for i := 2; i+4 <= len(jpg); {
		if jpg[i] != 0xff {
			return 0
		}
		marker, size := jpg[i+1], int(binary.BigEndian.Uint16(jpg[i+2:]))
		if marker == 0xda || size < 2 || i+2+size > len(jpg) {
			return 0
		}
		segment := jpg[i+4 : i+2+size]
		if marker == 0xe1 && len(segment) > 14 && string(segment[:6]) == "Exif\x00\x00" {
			return tiffOrientation(segment[6:])
		}
		i += 2 + size
	}
	return 0
}

// tiffOrientation 从 TIFF 头与 IFD 中读出 Orientation 值。
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 0
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0
	}
	ifd := int(order.Uint32(t[4:]))
	if ifd < 8 || ifd+2 > len(t) {
		return 0
	}
	n := int(order.Uint16(t[ifd:]))
	for entry := ifd + 2; entry+12 <= len(t) && n > 0; entry, n = entry+12, n-1 {
		if order.Uint16(t[entry:]) == 0x0112 && order.Uint16(t[entry+2:]) == 3 {
			o := int(order.Uint16(t[entry+8:]))
			if o >= 1 && o <= 8 {
				return o
			}
			return 0
		}
	}
	return 0
}
