package desktop

import "fmt"

// Rect 是物理像素坐标矩形；JSON 字段与 Win32 RECT 对应。
type Rect struct {
	Left   int32 `json:"left"`
	Top    int32 `json:"top"`
	Right  int32 `json:"right"`
	Bottom int32 `json:"bottom"`
}

// Width 返回矩形宽度。
func (r Rect) Width() int32 { return r.Right - r.Left }

// Height 返回矩形高度。
func (r Rect) Height() int32 { return r.Bottom - r.Top }

// String 便于日志直接打印矩形。
func (r Rect) String() string {
	return fmt.Sprintf("[%d,%d,%d,%d](%dx%d)", r.Left, r.Top, r.Right, r.Bottom, r.Width(), r.Height())
}

// Monitor 描述一个显示器的物理像素矩形、工作区和 DPI。
type Monitor struct {
	Device  string
	Primary bool
	Monitor Rect
	Work    Rect
	DPI     uint32
}

// ScreenWidthDIP 返回显示器宽度，单位为 DIP。
func (m Monitor) ScreenWidthDIP() float32 {
	scale := float64(m.DPI) / 96
	if scale <= 0 {
		scale = 1
	}
	return float32(float64(m.Monitor.Width()) / scale)
}

// ScreenHeightDIP 返回显示器高度，单位为 DIP。
func (m Monitor) ScreenHeightDIP() float32 {
	scale := float64(m.DPI) / 96
	if scale <= 0 {
		scale = 1
	}
	return float32(float64(m.Monitor.Height()) / scale)
}

// BarHeightDIP 是顶栏的逻辑高度。
const BarHeightDIP = 32
