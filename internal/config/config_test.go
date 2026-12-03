package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoad_MissingFileGivesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "none.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.FastInterval != time.Second {
		t.Errorf("got %v", cfg.Agent.FastInterval)
	}
}

func TestLoad_OverridesAndDurations(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(p, []byte("spike:\n  threshold_pct: 70\n  sustain: 3s\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Spike.ThresholdPct != 70 || cfg.Spike.Sustain != 3*time.Second || cfg.Spike.Recover != 10*time.Second {
		t.Errorf("got %+v", cfg.Spike)
	}
}

func TestLoad_RejectsInvalid(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(p, []byte("spike:\n  threshold_pct: 150\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err == nil {
		t.Error("expected error")
	}
}

func TestLoad_PartialStoreKeepsRetentionDefaults(t *testing.T) {
	p := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(p, []byte("store:\n  path: /tmp/x.db\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Store.Path != "/tmp/x.db" || cfg.Store.RawRetention != 24*time.Hour {
		t.Errorf("got %+v", cfg.Store)
	}
}

func TestValidate_TelegramNeedsChatID(t *testing.T) {
	c := Default()
	c.Alerts.Telegram.Enabled = true
	if err := c.Validate(); err == nil {
		t.Fatal("expected error without chat_id")
	}
	c.Alerts.Telegram.ChatID = "42"
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.Alerts.Telegram.APIURL = "http://api.telegram.org"
	if err := c.Validate(); err == nil {
		t.Fatal("expected error for plain http")
	}
}
