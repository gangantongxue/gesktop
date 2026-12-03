package taskbar

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSnapshotValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		state   Snapshot
		wantErr bool
	}{
		{
			name: "valid window snapshot",
			state: Snapshot{
				Version:  stateVersion,
				OwnerPID: 1,
				Mode:     modeWindow,
			},
		},
		{
			name: "valid autohide snapshot",
			state: Snapshot{
				Version:  stateVersion,
				OwnerPID: 1,
				Mode:     modeAutoHide,
			},
		},
		{
			name: "valid spi snapshot",
			state: Snapshot{
				Version:  stateVersion,
				OwnerPID: 1,
				Mode:     modeSPI,
			},
		},
		{
			name: "valid legacy snapshot",
			state: Snapshot{
				Version:  stateVersion,
				OwnerPID: 1,
				Mode:     modeLegacy,
			},
		},
		{
			name: "unsupported version",
			state: Snapshot{
				Version:  stateVersion + 1,
				OwnerPID: 1,
				Mode:     modeAutoHide,
			},
			wantErr: true,
		},
		{
			name: "unsupported mode",
			state: Snapshot{
				Version:  stateVersion,
				OwnerPID: 1,
				Mode:     "unknown",
			},
			wantErr: true,
		},
		{
			name: "missing owner pid",
			state: Snapshot{
				Version: stateVersion,
				Mode:    modeAutoHide,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.state.validate()
			if tt.wantErr && err == nil {
				t.Fatal("validate returned nil, want error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("validate returned error: %v", err)
			}
		})
	}
}

func TestUsesSPIWorkArea(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		mode string
		want bool
	}{
		{modeWindow, true},
		{modeSPI, true},
		{modeAutoHide, false},
		{modeLegacy, false},
	} {
		if got := usesSPIWorkArea(tt.mode); got != tt.want {
			t.Errorf("usesSPIWorkArea(%q) = %v, want %v", tt.mode, got, tt.want)
		}
	}
}

func TestWriteReadRemoveState(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "taskbar-guard.json")
	want := Snapshot{
		Version:       stateVersion,
		OwnerPID:      os.Getpid(),
		Mode:          modeSPI,
		AutoHideState: 3,
		Taskbar: TaskbarState{
			Primary:   WindowState{Handle: 1, Visible: true},
			Secondary: []WindowState{{Handle: 2, Visible: false}},
		},
		WorkAreas: []MonitorWorkArea{{
			Device:  `\\.\DISPLAY1`,
			Primary: true,
			Work:    Rect{Left: 0, Top: 0, Right: 1707, Bottom: 1019},
			Monitor: Rect{Left: 0, Top: 0, Right: 1707, Bottom: 1067},
			DPI:     108,
		}},
		SnapUI: &SnapUISettings{
			EnableSnapBar:          RegistryDWORD{Exists: true, Value: 1},
			EnableSnapAssistFlyout: RegistryDWORD{},
		},
		CreatedAt: time.Now().UTC().Truncate(time.Second),
	}

	if err := WriteState(path, want); err != nil {
		t.Fatalf("WriteState returned error: %v", err)
	}
	got, err := ReadState(path)
	if err != nil {
		t.Fatalf("ReadState returned error: %v", err)
	}
	if got.Version != want.Version || got.OwnerPID != want.OwnerPID {
		t.Fatalf("ReadState returned version=%d ownerPID=%d, want %d and %d", got.Version, got.OwnerPID, want.Version, want.OwnerPID)
	}
	if got.Mode != want.Mode || got.AutoHideState != want.AutoHideState {
		t.Fatalf("ReadState returned mode=%q autoHide=%d, want %q and %d", got.Mode, got.AutoHideState, want.Mode, want.AutoHideState)
	}
	if got.Taskbar.Primary != want.Taskbar.Primary {
		t.Fatalf("ReadState returned primary=%+v, want %+v", got.Taskbar.Primary, want.Taskbar.Primary)
	}
	if len(got.Taskbar.Secondary) != 1 || got.Taskbar.Secondary[0] != want.Taskbar.Secondary[0] {
		t.Fatalf("ReadState returned secondary=%+v, want %+v", got.Taskbar.Secondary, want.Taskbar.Secondary)
	}
	if len(got.WorkAreas) != 1 || got.WorkAreas[0] != want.WorkAreas[0] {
		t.Fatalf("ReadState returned workAreas=%+v, want %+v", got.WorkAreas, want.WorkAreas)
	}
	if got.SnapUI == nil || *got.SnapUI != *want.SnapUI {
		t.Fatalf("ReadState returned snapUI=%+v, want %+v", got.SnapUI, want.SnapUI)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("ReadState returned createdAt=%v, want %v", got.CreatedAt, want.CreatedAt)
	}

	if err := RemoveState(path); err != nil {
		t.Fatalf("RemoveState returned error: %v", err)
	}
	if _, err := ReadState(path); !errors.Is(err, errStateNotFound) {
		t.Fatalf("ReadState after remove returned %v, want errStateNotFound", err)
	}
}

func TestReadV1StateMigratesToLegacy(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "taskbar-guard.json")
	data := []byte(`{
  "version": 1,
  "ownerPid": 123,
  "primary": {"hwnd": 11, "visible": true},
  "secondaryTaskbars": [{"hwnd": 22, "visible": false}],
  "createdAt": "2026-11-30T00:00:00Z"
}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadState(path)
	if err != nil {
		t.Fatalf("ReadState returned error: %v", err)
	}
	if got.Mode != modeLegacy {
		t.Fatalf("mode = %q, want %q", got.Mode, modeLegacy)
	}
	if got.Taskbar.Primary.Handle != 11 || !got.Taskbar.Primary.Visible {
		t.Fatalf("primary = %+v", got.Taskbar.Primary)
	}
	if len(got.Taskbar.Secondary) != 1 || got.Taskbar.Secondary[0].Handle != 22 {
		t.Fatalf("secondary = %+v", got.Taskbar.Secondary)
	}
}

func TestRecoverStaleStateKeepsAliveOwner(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "taskbar-guard.json")
	state := Snapshot{
		Version:  stateVersion,
		OwnerPID: os.Getpid(),
		Mode:     modeAutoHide,
		Taskbar:  TaskbarState{Primary: WindowState{Handle: 1, Visible: true}},
	}
	if err := WriteState(path, state); err != nil {
		t.Fatalf("WriteState returned error: %v", err)
	}

	if err := RecoverStaleState(path); err != nil {
		t.Fatalf("RecoverStaleState returned error: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state file should remain while owner is alive: %v", err)
	}
}
