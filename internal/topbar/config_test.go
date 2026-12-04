package topbar

import (
	"slices"
	"testing"
)

// SetPinned 要能把通配常驻项一起撤掉，才能从扩展层真正取消固定。
func TestTraySetPinned(t *testing.T) {
	cfg := TrayConfig{
		Pinned: []string{"*clash*"},
		Hidden: []string{"onedrive.exe"},
	}
	if !cfg.SetPinned("clash-verge.exe", false) {
		t.Fatal("取消固定应该改变配置")
	}
	if len(cfg.Pinned) != 0 {
		t.Fatalf("Pinned = %v, want empty", cfg.Pinned)
	}
	if !slices.Contains(cfg.Hidden, "clash-verge.exe") {
		t.Fatalf("Hidden = %v, want clash-verge.exe", cfg.Hidden)
	}

	if !cfg.SetPinned("onedrive.exe", true) {
		t.Fatal("固定应该改变配置")
	}
	if slices.Contains(cfg.Hidden, "onedrive.exe") {
		t.Fatalf("Hidden = %v, want no onedrive.exe", cfg.Hidden)
	}
	if !slices.Contains(cfg.Pinned, "onedrive.exe") {
		t.Fatalf("Pinned = %v, want onedrive.exe", cfg.Pinned)
	}

	if cfg.SetPinned("onedrive.exe", true) {
		t.Fatal("重复固定不应改变配置")
	}
}
