package taskbar

import "testing"

func TestIsTaskbarClass(t *testing.T) {
	tests := []struct {
		name  string
		class string
		want  bool
	}{
		{name: "primary", class: primaryTaskbarClass, want: true},
		{name: "secondary", class: secondaryTaskbarClass, want: true},
		{name: "empty", class: "", want: false},
		{name: "other window", class: "Notepad", want: false},
		{name: "case sensitive", class: "shell_traywnd", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTaskbarClass(tt.class); got != tt.want {
				t.Errorf("isTaskbarClass(%q) = %v, want %v", tt.class, got, tt.want)
			}
		})
	}
}

func TestShouldQueueHide(t *testing.T) {
	tests := []struct {
		name     string
		idObject uint32
		idChild  uint32
		want     bool
	}{
		{name: "window itself", idObject: objIDWindow, idChild: childIDSelf, want: true},
		{name: "child object", idObject: objIDWindow, idChild: 1, want: false},
		{name: "non-window object", idObject: 0, idChild: childIDSelf, want: false},
		{name: "both invalid", idObject: 0, idChild: 1, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldQueueHide(tt.idObject, tt.idChild); got != tt.want {
				t.Errorf("shouldQueueHide(%d, %d) = %v, want %v", tt.idObject, tt.idChild, got, tt.want)
			}
		})
	}
}
