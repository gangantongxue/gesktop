package wallpaper

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestLoadSolid(t *testing.T) {
	snap, err := load(Info{Mode: ModeSolid, Color: RGB{R: 12, G: 34, B: 56}})
	if err != nil {
		t.Fatalf("load() error: %v", err)
	}
	if snap.Bitmap != nil || snap.Color != ui.RGB(12, 34, 56) {
		t.Fatalf("load() = %+v", snap)
	}
}

func TestLoadImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	path := filepath.Join(t.TempDir(), "wallpaper.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	snap, err := load(Info{Mode: ModePicture, Path: path, Style: StyleStretch})
	if err != nil {
		t.Fatalf("load() error: %v", err)
	}
	if snap.Bitmap == nil || snap.Fit != ui.FillBox || snap.Tile {
		t.Fatalf("load() = %+v", snap)
	}
}

func TestLoadScalesAndCaches(t *testing.T) {
	SetMaxSide(32)
	defer SetMaxSide(0)

	img := image.NewNRGBA(image.Rect(0, 0, 128, 64))
	for y := range 64 {
		for x := range 128 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), A: 255})
		}
	}
	path := filepath.Join(t.TempDir(), "large.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()

	snap, err := load(Info{Mode: ModePicture, Path: path, Style: StyleFill})
	if err != nil {
		t.Fatalf("load() error: %v", err)
	}
	if w, h := snap.Bitmap.Size(); max(w, h) > 32 {
		t.Fatalf("缩略图尺寸 = %dx%d，期望最长边不超过 32", w, h)
	}
	if _, ok := cachedJPEG(cacheKey(path, 32, StyleFill)); !ok {
		t.Fatal("缩略图未进入缓存")
	}
}
