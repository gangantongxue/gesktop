package desktop

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestPopupAnchorX(t *testing.T) {
	tests := []struct {
		name      string
		placement mygo.Placement
		width     int
		anchorW   float32
		want      float32
	}{
		{"right aligned", mygo.PlacementBottomEnd, 360, 28, 346},
		{"left aligned", mygo.PlacementBottomStart, 260, 24, 12},
		{"centered", mygo.PlacementBottom, 280, 28, 140},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := popupAnchorX(tt.placement, tt.width, tt.anchorW); got != tt.want {
				t.Fatalf("popupAnchorX(%q, %d, %v) = %v, want %v", tt.placement, tt.width, tt.anchorW, got, tt.want)
			}
		})
	}
}
