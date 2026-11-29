package components

import (
	"math"
	"testing"
	"time"
)

func TestInhaleSpecTransition(t *testing.T) {
	tr := DefaultInhaleSpec().Transition()
	if tr.Enter == nil || tr.Exit == nil {
		t.Fatalf("enter = %v, exit = %v, want both set", tr.Enter, tr.Exit)
	}
	if tr.Duration != 150*time.Millisecond || tr.ExitDuration != tr.Duration {
		t.Fatalf("duration = %v, exit = %v, want both 150ms", tr.Duration, tr.ExitDuration)
	}
	if tr.Enter.X != tr.Exit.X || tr.Enter.Y != tr.Exit.Y ||
		tr.Enter.Scale != tr.Exit.Scale || tr.Enter.Opacity != tr.Exit.Opacity || !tr.Enter.Flip || !tr.Exit.Flip {
		t.Fatalf("enter %+v and exit %+v must share geometry", *tr.Enter, *tr.Exit)
	}
	if tr.Enter.Scale <= 0 || tr.Enter.Scale >= 1 || tr.Enter.Opacity != 0 {
		t.Fatalf("enter must shrink and fade: %+v", *tr.Enter)
	}
	if !tr.Position || tr.Size || tr.Colors || tr.Shadows {
		t.Fatalf("only Position should animate, got %+v", tr)
	}
	for _, x := range []float32{0, 0.1, 0.25, 0.5, 0.75, 0.9, 1} {
		// EaseOut(t) 与 EaseIn(1-t) 互补，即入场是退场的时间倒放。
		if got := math.Abs(float64(tr.Ease(x) + tr.ExitEase(1-x) - 1)); got > 1e-5 {
			t.Fatalf("ease at %v is not the reverse of exit: %v", x, got)
		}
	}
}

func TestInhaleSpecNormalized(t *testing.T) {
	tests := []struct {
		name string
		in   InhaleSpec
		want InhaleSpec
	}{
		{
			name: "defaults",
			in:   InhaleSpec{},
			want: InhaleSpec{Duration: 150 * time.Millisecond, Scale: 0.2},
		},
		{
			name: "custom",
			in:   InhaleSpec{Duration: 80 * time.Millisecond, Scale: 0.5, X: -4, Y: 8, OriginX: 1, OriginY: 0.5},
			want: InhaleSpec{Duration: 80 * time.Millisecond, Scale: 0.5, X: -4, Y: 8, OriginX: 1, OriginY: 0.5},
		},
		{
			name: "clamped",
			in:   InhaleSpec{Duration: -1, Scale: 1.2, OriginX: -2, OriginY: 3},
			want: InhaleSpec{Duration: -1, Scale: 0.2, OriginY: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.normalized(); got != tt.want {
				t.Fatalf("normalized() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
