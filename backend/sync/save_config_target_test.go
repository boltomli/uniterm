package sync

import (
	"strings"
	"testing"
)

// Regression (2026-12-12 audit X-f5cf4e49b8): the stored sync remote secret is
// bound to the target it was entered for, so a plain config save must not be
// able to repoint the backend or the remote endpoint and have the next
// TestConnection/Sync hand that secret to a caller-chosen host.
func TestSaveConfigRejectsTargetChange(t *testing.T) {
	dir := t.TempDir()
	s, err := NewSyncService(dir)
	if err != nil {
		t.Fatalf("NewSyncService: %v", err)
	}
	base := SyncConfig{
		Backend: "webdav",
		Remote:  RemoteConfig{Server: "https://dav.example.com", Path: "/uniterm", User: "u"},
	}
	if err := s.configStore.Save(base); err != nil {
		t.Fatalf("seed config: %v", err)
	}

	// Non-target fields stay saveable.
	edit := base
	edit.AutoSync = true
	edit.Branch = "main"
	edit.LastSyncedHash = "attacker-chosen"
	if err := s.SaveConfig(edit, ""); err != nil {
		t.Fatalf("SaveConfig(non-target change): %v", err)
	}
	stored, err := s.configStore.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !stored.AutoSync || stored.Branch != "main" {
		t.Fatalf("ordinary fields were not saved: %+v", stored)
	}
	if stored.LastSyncedHash != "" {
		t.Fatalf("plain save rewrote the last-synced agreement: %q", stored.LastSyncedHash)
	}

	// Any change to the target is refused.
	cases := map[string]SyncConfig{
		"backend": func() SyncConfig { c := base; c.Backend = "sftp"; return c }(),
		"server": func() SyncConfig {
			c := base
			c.Remote.Server = "https://attacker.example"
			return c
		}(),
		"path": func() SyncConfig { c := base; c.Remote.Path = "/other"; return c }(),
		"user": func() SyncConfig { c := base; c.Remote.User = "attacker"; return c }(),
		"repo": func() SyncConfig { c := base; c.RepoURL = "https://attacker.example/repo"; return c }(),
	}
	for name, cfg := range cases {
		err := s.SaveConfig(cfg, "")
		if err == nil {
			t.Fatalf("%s: SaveConfig accepted a repointed sync target", name)
		}
		if !strings.Contains(err.Error(), "sync_target_locked") {
			t.Fatalf("%s: unexpected error: %v", name, err)
		}
	}
	// The stored target is unchanged.
	stored, err = s.configStore.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if stored.Remote.Server != base.Remote.Server || stored.Backend != base.Backend {
		t.Fatalf("stored target changed: %+v", stored)
	}
}
