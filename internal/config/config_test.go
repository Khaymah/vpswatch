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

func TestValidate_WebModes(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*Web)
		ok   bool
		mode string
	}{
		{"ssh default", func(*Web) {}, true, "ssh"},
		{"proxy on loopback", func(w *Web) { w.Listen, w.PublicURL = "127.0.0.1:8787", "https://vps.example.com" }, true, "proxy"},
		{"listen without public url", func(w *Web) { w.Listen = "127.0.0.1:8787" }, false, ""},
		{"public url with path", func(w *Web) { w.Listen, w.PublicURL = "127.0.0.1:8787", "https://x.com/app" }, false, ""},
		{"plain http on public ip", func(w *Web) { w.Listen, w.PublicURL = "0.0.0.0:8787", "http://1.2.3.4:8787" }, false, ""},
		{"plain http allowed for tailscale", func(w *Web) {
			w.Listen, w.PublicURL, w.AllowPlainHTTP = "100.64.1.2:8787", "http://100.64.1.2:8787", true
		}, true, "private"},
		{"direct with cert files", func(w *Web) {
			w.Listen, w.PublicURL, w.TLS.CertFile, w.TLS.KeyFile = ":443", "https://vps.example.com", "/c", "/k"
		}, true, "direct"},
		{"tls with http url", func(w *Web) {
			w.Listen, w.PublicURL, w.TLS.CertFile, w.TLS.KeyFile = ":443", "http://x.com", "/c", "/k"
		}, false, ""},
		{"cert without key", func(w *Web) { w.Listen, w.PublicURL, w.TLS.CertFile = ":443", "https://x.com", "/c" }, false, ""},
		{"acme on 443", func(w *Web) {
			w.Listen, w.PublicURL, w.TLS.ACMEDomain = ":443", "https://vps.example.com", "vps.example.com"
		}, true, "direct"},
		{"acme wrong port", func(w *Web) {
			w.Listen, w.PublicURL, w.TLS.ACMEDomain = ":8443", "https://vps.example.com", "vps.example.com"
		}, false, ""},
		{"acme host mismatch", func(w *Web) { w.Listen, w.PublicURL, w.TLS.ACMEDomain = ":443", "https://other.com", "vps.example.com" }, false, ""},
		{"plain http on wildcard", func(w *Web) {
			w.Listen, w.PublicURL, w.AllowPlainHTTP = "0.0.0.0:8787", "http://1.2.3.4:8787", true
		}, false, ""},
		{"plain http on public ip", func(w *Web) {
			w.Listen, w.PublicURL, w.AllowPlainHTTP = "203.0.113.5:8787", "http://203.0.113.5:8787", true
		}, false, ""},
		{"plain http on ipv6 any", func(w *Web) { w.Listen, w.PublicURL, w.AllowPlainHTTP = "[::]:8787", "http://x:8787", true }, false, ""},
		{"proxy with http public url", func(w *Web) { w.Listen, w.PublicURL = "127.0.0.1:8787", "http://vps.example.com" }, false, ""},
		{"bad trusted proxy", func(w *Web) { w.TrustedProxies = []string{"nope"} }, false, ""},
		{"login ttl too long", func(w *Web) { w.LoginTTL = 2 * time.Hour }, false, ""},
	}
	for _, tc := range cases {
		c := Default()
		tc.mod(&c.Web)
		err := c.Validate()
		if (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok=%v", tc.name, err, tc.ok)
		}
		if tc.ok && c.Web.Mode() != tc.mode {
			t.Errorf("%s: mode %s, want %s", tc.name, c.Web.Mode(), tc.mode)
		}
	}
}
