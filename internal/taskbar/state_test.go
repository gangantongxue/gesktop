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
			name: "valid snapshot",
			state: Snapshot{
				Version:  stateVersion,
				OwnerPID: 1,
			},
		},
		{
			name: "unsupported version",
			state: Snapshot{
				Version:  stateVersion + 1,
				OwnerPID: 1,
			},
			wantErr: true,
		},
		{
			name: "missing owner pid",
			state: Snapshot{
				Version: stateVersion,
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

func TestWriteReadRemoveState(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "taskbar-guard.json")
	want := Snapshot{
		Version:   stateVersion,
		OwnerPID:  os.Getpid(),
		Primary:   WindowState{Handle: 1, Visible: true},
		Secondary: []WindowState{{Handle: 2, Visible: false}},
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
	if got.Primary != want.Primary {
		t.Fatalf("ReadState returned primary=%+v, want %+v", got.Primary, want.Primary)
	}
	if len(got.Secondary) != 1 || got.Secondary[0] != want.Secondary[0] {
		t.Fatalf("ReadState returned secondary=%+v, want %+v", got.Secondary, want.Secondary)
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

func TestRecoverStaleStateKeepsAliveOwner(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "taskbar-guard.json")
	state := Snapshot{
		Version:  stateVersion,
		OwnerPID: os.Getpid(),
		Primary:  WindowState{Handle: 1, Visible: true},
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
