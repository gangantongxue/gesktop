package wallpaper

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

func TestParseStyle(t *testing.T) {
	tests := []struct {
		name   string
		style  string
		tile   string
		expect Style
	}{
		{name: "居中", style: "0", tile: "0", expect: StyleCenter},
		{name: "拉伸", style: "2", tile: "0", expect: StyleStretch},
		{name: "适应", style: "6", tile: "0", expect: StyleFit},
		{name: "填充", style: "10", tile: "0", expect: StyleFill},
		{name: "跨屏", style: "22", tile: "0", expect: StyleSpan},
		{name: "平铺优先于样式", style: "10", tile: "1", expect: StyleTile},
		{name: "未知按填充", style: "99", tile: "0", expect: StyleFill},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseStyle(tt.style, tt.tile); got != tt.expect {
				t.Fatalf("parseStyle(%q, %q) = %d, want %d", tt.style, tt.tile, got, tt.expect)
			}
		})
	}
}

func TestParseColor(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		expect RGB
		ok     bool
	}{
		{name: "正常", input: "12 34 56", expect: RGB{R: 12, G: 34, B: 56}, ok: true},
		{name: "空白", input: "  0 255 1 ", expect: RGB{R: 0, G: 255, B: 1}, ok: true},
		{name: "缺一", input: "1 2", ok: false},
		{name: "越界", input: "1 2 256", ok: false},
		{name: "非数字", input: "a b c", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseColor(tt.input)
			if ok != tt.ok || got != tt.expect {
				t.Fatalf("parseColor(%q) = (%+v, %v), want (%+v, %v)", tt.input, got, ok, tt.expect, tt.ok)
			}
		})
	}
}

func TestDecodeTranscodedPath(t *testing.T) {
	want := `C:\Users\test\Pictures\wallpaper.jpg`
	data := make([]byte, 24)
	for _, u := range utf16.Encode([]rune(want)) {
		var pair [2]byte
		binary.LittleEndian.PutUint16(pair[:], u)
		data = append(data, pair[:]...)
	}
	data = append(data, 0, 0, 0xff, 0xff) // 结尾 NUL 与无关尾部数据

	if got := decodeTranscodedPath(data); got != want {
		t.Fatalf("decodeTranscodedPath() = %q, want %q", got, want)
	}
	if got := decodeTranscodedPath([]byte("short")); got != "" {
		t.Fatalf("短数据应返回空字符串，得到 %q", got)
	}
}

func TestResolve(t *testing.T) {
	transcoded := make([]byte, 24)
	for _, u := range utf16.Encode([]rune(`C:\cache\current.jpg`)) {
		var pair [2]byte
		binary.LittleEndian.PutUint16(pair[:], u)
		transcoded = append(transcoded, pair[:]...)
	}
	transcoded = append(transcoded, 0, 0)

	t.Run("转码路径优先", func(t *testing.T) {
		got := resolve(settings{
			wallpaper:      `C:\old.jpg`,
			style:          "10",
			background:     "1 2 3",
			transcoded:     transcoded,
			backgroundType: 2,
		}, `C:\cached.jpg`)
		if got.Path != `C:\cache\current.jpg` || got.Mode != ModeSlideshow || got.Style != StyleFill {
			t.Fatalf("resolve() = %+v", got)
		}
	})

	t.Run("纯色忽略图片", func(t *testing.T) {
		got := resolve(settings{
			wallpaper:      `C:\old.jpg`,
			background:     "10 20 30",
			transcoded:     transcoded,
			backgroundType: 1,
		}, `C:\cached.jpg`)
		if got.Mode != ModeSolid || got.Path != "" || got.Color != (RGB{10, 20, 30}) {
			t.Fatalf("resolve() = %+v", got)
		}
	})

	t.Run("回退到注册表路径", func(t *testing.T) {
		got := resolve(settings{wallpaper: `C:\set.jpg`, style: "6"}, `C:\cached.jpg`)
		if got.Path != `C:\set.jpg` || got.Style != StyleFit {
			t.Fatalf("resolve() = %+v", got)
		}
	})

	t.Run("回退到转码缓存", func(t *testing.T) {
		got := resolve(settings{}, `C:\cached.jpg`)
		if got.Path != `C:\cached.jpg` || got.Mode != ModePicture {
			t.Fatalf("resolve() = %+v", got)
		}
	})
}

func TestFitForStyle(t *testing.T) {
	tests := map[Style]ui.Fit{
		StyleCenter:  ui.NaturalSize,
		StyleStretch: ui.FillBox,
		StyleFit:     ui.Contain,
		StyleFill:    ui.Cover,
		StyleSpan:    ui.Cover,
		StyleTile:    ui.Cover,
	}
	for style, want := range tests {
		if got := fitForStyle(style); got != want {
			t.Fatalf("fitForStyle(%d) = %d, want %d", style, got, want)
		}
	}
}
