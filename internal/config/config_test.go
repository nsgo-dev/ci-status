package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Addr != ":8099" {
		t.Errorf("Addr = %q, want :8099", cfg.Addr)
	}
	if cfg.SyncInterval != 5*time.Minute {
		t.Errorf("SyncInterval = %v, want 5m", cfg.SyncInterval)
	}
	if cfg.SyncProjectLimit != 6 || cfg.SyncMaxPages != 3 {
		t.Errorf("limits = (%d, %d), want (6, 3)", cfg.SyncProjectLimit, cfg.SyncMaxPages)
	}
	if cfg.DemoOrg != "nsgo-dev" {
		t.Errorf("DemoOrg = %q, want nsgo-dev", cfg.DemoOrg)
	}
}

func TestLoadOverrides(t *testing.T) {
	t.Setenv("ADDR", ":9000")
	t.Setenv("SYNC_INTERVAL", "90s")
	t.Setenv("SYNC_PROJECT_LIMIT", "2")
	t.Setenv("SYNC_MAX_PAGES", "10")
	t.Setenv("SYNC_TIMEOUT", "5s")
	t.Setenv("DEMO_ORG", "example-org")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Addr != ":9000" || cfg.SyncProjectLimit != 2 || cfg.SyncMaxPages != 10 {
		t.Errorf("unexpected config: %+v", cfg)
	}
	if cfg.SyncInterval != 90*time.Second || cfg.SyncTimeout != 5*time.Second {
		t.Errorf("unexpected durations: %+v", cfg)
	}
	if cfg.DemoOrg != "example-org" {
		t.Errorf("DemoOrg = %q, want example-org", cfg.DemoOrg)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	t.Setenv("SYNC_MAX_PAGES", "zero")
	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want parse error")
	}
}
