//go:build windows

package desktop

import (
	"fmt"
	"image"
	"log/slog"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/egoist/mygo/ui"
)

var (
	gdi32Capture        = windows.NewLazySystemDLL("gdi32.dll")
	procGetDC           = user32Desktop.NewProc("GetDC")
	procReleaseDC       = user32Desktop.NewProc("ReleaseDC")
	procCreateCompatDC  = gdi32Capture.NewProc("CreateCompatibleDC")
	procCreateCompatBmp = gdi32Capture.NewProc("CreateCompatibleBitmap")
	procSelectObject    = gdi32Capture.NewProc("SelectObject")
	procBitBlt          = gdi32Capture.NewProc("BitBlt")
	procGetDIBits       = gdi32Capture.NewProc("GetDIBits")
	procDeleteObject    = gdi32Capture.NewProc("DeleteObject")
	procDeleteDC        = gdi32Capture.NewProc("DeleteDC")
	procPrintWindow     = user32Desktop.NewProc("PrintWindow")
)

const (
	srcCopy    = 0x00CC0020
	captureBLT = 0x40000000
	biRGB      = 0
)

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

// captureWindowBackdrop 在 flyout 显示前截取它所在屏幕区域。
// 这样独立 flyout 的玻璃能看到实际被压在下面的应用，而不是固定壁纸。
func captureWindowBackdrop(hwnd uintptr) (*ui.Bitmap, error) {
	if hwnd == 0 {
		return nil, fmt.Errorf("missing flyout window")
	}
	r := windowRect(hwnd)
	return captureRect(int(r.Left), int(r.Top), int(r.Right-r.Left), int(r.Bottom-r.Top))
}

// pwRenderFullContent 让 PrintWindow 读取 DirectComposition/GPU 合成的内容；
// 不带这个标志时，硬件加速窗口只会截到一块空白。
const pwRenderFullContent = 2

// captureWindowSnapshot 截取一个窗口自身的画面，用于吸入动画的快照。
// PrintWindow 能拿到被遮挡的窗口，失败时回退到截取它所在的屏幕矩形
// （此时要求它在最前，否则会截到别的窗口）。
func captureWindowSnapshot(hwnd uintptr) (*ui.Bitmap, error) {
	if hwnd == 0 {
		return nil, fmt.Errorf("missing window")
	}
	r := windowRect(hwnd)
	width, height := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid window rect %dx%d", width, height)
	}
	if image, err := printWindow(hwnd, width, height); err == nil && image != nil {
		return image, nil
	} else if image == nil {
		slog.Debug("PrintWindow snapshot; falling back to screen capture", "err", err)
	}
	return captureRect(int(r.Left), int(r.Top), width, height)
}

// printWindow 用 PrintWindow 把窗口画进内存 DC 再读成位图。
func printWindow(hwnd uintptr, width, height int) (*ui.Bitmap, error) {
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memDC)

	bitmap, _, _ := procCreateCompatBmp.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bitmap)

	old, _, _ := procSelectObject.Call(memDC, bitmap)
	if old == 0 {
		return nil, fmt.Errorf("SelectObject failed")
	}
	defer procSelectObject.Call(memDC, old)

	ret, _, callErr := procPrintWindow.Call(hwnd, memDC, pwRenderFullContent)
	if ret == 0 {
		return nil, fmt.Errorf("PrintWindow: %w", callErr)
	}
	return readDIBits(memDC, bitmap, width, height)
}

// captureRect 截取屏幕上的一个物理像素矩形。
func captureRect(left, top, width, height int) (*ui.Bitmap, error) {
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid capture rect %dx%d", width, height)
	}

	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("GetDC failed")
	}
	defer procReleaseDC.Call(0, screenDC)

	memDC, _, _ := procCreateCompatDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed")
	}
	defer procDeleteDC.Call(memDC)

	bitmap, _, _ := procCreateCompatBmp.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, fmt.Errorf("CreateCompatibleBitmap failed")
	}
	defer procDeleteObject.Call(bitmap)

	old, _, _ := procSelectObject.Call(memDC, bitmap)
	if old == 0 {
		return nil, fmt.Errorf("SelectObject failed")
	}
	defer procSelectObject.Call(memDC, old)

	ret, _, callErr := procBitBlt.Call(
		memDC, 0, 0, uintptr(width), uintptr(height),
		screenDC, uintptr(left), uintptr(top),
		srcCopy|captureBLT,
	)
	if ret == 0 {
		return nil, fmt.Errorf("BitBlt: %w", callErr)
	}
	return readDIBits(memDC, bitmap, width, height)
}

// readDIBits 把内存 DC 里的 32 位位图读成 top-down RGBA。
// GetDIBits 使用 bottom-up BGRA，这里逐行翻转并换通道。
func readDIBits(memDC, bitmap uintptr, width, height int) (*ui.Bitmap, error) {
	info := bitmapInfo{}
	info.Header.Size = uint32(unsafe.Sizeof(info.Header))
	info.Header.Width = int32(width)
	info.Header.Height = int32(height)
	info.Header.Planes = 1
	info.Header.BitCount = 32
	info.Header.Compression = biRGB

	bits := make([]byte, width*height*4)
	lines, _, callErr := procGetDIBits.Call(
		memDC,
		bitmap,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&bits[0])),
		uintptr(unsafe.Pointer(&info)),
		0,
	)
	runtime.KeepAlive(bits)
	if lines == 0 {
		return nil, fmt.Errorf("GetDIBits: %w", callErr)
	}

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	rowBytes := width * 4
	for y := range height {
		src := (height - 1 - y) * rowBytes
		dst := y * img.Stride
		for x := range width {
			si := src + x*4
			di := dst + x*4
			img.Pix[di+0] = bits[si+2]
			img.Pix[di+1] = bits[si+1]
			img.Pix[di+2] = bits[si+0]
			img.Pix[di+3] = 255
		}
	}
	return ui.NewBitmap(img), nil
}
