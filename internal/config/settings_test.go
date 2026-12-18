package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestSettings_RoundTripThroughTheOverlay(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("agent:\n  state_dir: "+dir+"\nweb:\n  session_idle: 20m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	base, _, err := LoadWithSettings(cfgPath)
	if err != nil || base.Language != "ar" || base.Insights.UnusedAfterDays != 14 {
		t.Fatalf("base %+v %v", base.Settings(), err)
	}
	s := base.Settings()
	s.Language = "en"
	s.Alerts.Channels = []Channel{{ID: "team", Type: ChannelDiscord, Name: "Team", Enabled: true, MinSeverity: "critical", QuietFrom: "23:00", QuietTo: "07:00", Secret: "must-not-be-written"}} // allow-secret
	s.Insights.Ignored = []Ignore{{ID: "unused_apps", Until: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}}
	s.Projects = []Project{{Name: "عميل أ", Apps: []string{"pm2:shop-api"}}}
	if err := base.WithSettings(s).Validate(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, SettingsFile)
	if err := SaveSettings(file, s); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(file)
	if strings.Contains(string(raw), "must-not-be-written") {
		t.Error("a secret was written to settings.yaml")
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
		t.Errorf("settings mode %v", fi.Mode().Perm())
	}
	got, _, err := LoadWithSettings(cfgPath)
	if err != nil || got.Language != "en" || len(got.Alerts.Channels) != 1 || got.Alerts.Channels[0].QuietTo != "07:00" || got.Projects[0].Name != "عميل أ" {
		t.Fatalf("merged %+v %v", got.Settings(), err)
	}
	if got.Web.SessionIdle != 20*time.Minute {
		t.Error("the overlay changed a setting that only root may set")
	}
	if !got.Insights.IgnoredAt(time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC))["unused_apps"] || got.Insights.IgnoredAt(time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC))["unused_apps"] {
		t.Error("ignore expiry not honoured")
	}
	if err := os.WriteFile(file, []byte("language: xx\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if bad, warn, err := LoadWithSettings(cfgPath); err != nil || bad.Language != "ar" || warn == nil || !strings.Contains(warn.Error(), "is ignored") {
		t.Errorf("an invalid overlay must be ignored and reported, got %q warn=%v err=%v", bad.Language, warn, err)
	}
}

func TestSettings_RejectsHostileValues(t *testing.T) {
	ok := Default()
	cases := map[string]func(*Config){
		"language":     func(c *Config) { c.Language = "fr" },
		"channel id":   func(c *Config) { c.Alerts.Channels = []Channel{{ID: "../x", Type: ChannelSlack}} },
		"channel type": func(c *Config) { c.Alerts.Channels = []Channel{{ID: "a", Type: "smtp"}} },
		"duplicate id": func(c *Config) {
			c.Alerts.Channels = []Channel{{ID: "a", Type: ChannelSlack}, {ID: "a", Type: ChannelSlack}}
		},
		"quiet half": func(c *Config) { c.Alerts.Channels = []Channel{{ID: "a", Type: ChannelSlack, QuietFrom: "23:00"}} },
		"quiet format": func(c *Config) {
			c.Alerts.Channels = []Channel{{ID: "a", Type: ChannelSlack, QuietFrom: "25:00", QuietTo: "07:00"}}
		},
		"telegram chat": func(c *Config) {
			c.Alerts.Channels = []Channel{{ID: "a", Type: ChannelTelegram, Enabled: true, ChatID: "x y"}}
		},
		"control name":   func(c *Config) { c.Alerts.Channels = []Channel{{ID: "a", Type: ChannelSlack, Name: "a\x1b[31m"}} },
		"relative path":  func(c *Config) { c.Files.WatchPaths = []string{"etc"} },
		"dotdot path":    func(c *Config) { c.Files.ExtraRoots = []string{"/srv/../etc"} },
		"too many paths": func(c *Config) { c.Files.WatchPaths = make([]string, maxPaths+1) },
		"unused days":    func(c *Config) { c.Insights.UnusedAfterDays = 0 },
		"cooldown":       func(c *Config) { c.Alerts.Cooldown = time.Second },
		"digest hour":    func(c *Config) { c.Alerts.Digest.Hour = 24 },
		"project name":   func(c *Config) { c.Projects = []Project{{Name: ""}} },
		"sustain":        func(c *Config) { c.Spike.Sustain = 0 },
		"chat scope":     func(c *Config) { c.AI.ChatScopes = []string{"files"} },
		"repeated scope": func(c *Config) { c.AI.ChatScopes = []string{ChatScopeApps, ChatScopeApps} },
	}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range cases {
		c := Default()
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestValidateSecret_ChannelRules(t *testing.T) {
	good := map[string]string{
		ChannelDiscord:  "https://discord.com/api/webhooks/1/example",
		ChannelSlack:    "https://hooks.slack.com/services/example",
		ChannelWebhook:  "https://ops.example.com/hook?k=1",
		ChannelTelegram: "12345:xxxxxxxxxxxxxxxxxxxx",
	}
	for typ, secret := range good {
		if err := ValidateSecret(typ, secret); err != nil {
			t.Errorf("%s: %v", typ, err)
		}
	}
	bad := [][2]string{
		{ChannelDiscord, "https://discord.com.evil.example/api/webhooks/1/x"},
		{ChannelDiscord, "https://discord.com/api/other/1"},
		{ChannelDiscord, "http://discord.com/api/webhooks/1/x"},
		{ChannelDiscord, "https://user@discord.com/api/webhooks/1/x"},
		{ChannelSlack, "https://hooks.slack.com:8443/services/example"},
		{ChannelSlack, "https://slack.com/services/example"},
		{ChannelWebhook, "http://ops.example.com/hook"},
		{ChannelWebhook, "https://ops.example.com/a b"},
		{ChannelWebhook, "file:///etc/passwd"},
		{ChannelTelegram, "not-a-credential"},
		{"smtp", "https://example.com"},
	}
	for _, c := range bad {
		if err := ValidateSecret(c[0], c[1]); err == nil {
			t.Errorf("%s accepted %q", c[0], c[1])
		}
	}
}

func TestSecrets_FileIsPrivate(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", SecretsFile)
	if err := SaveSecrets(file, Secrets{"team": "https://hooks.slack.com/services/example"}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode().Perm())
	}
	got, err := LoadSecrets(file)
	if err != nil || got["team"] == "" {
		t.Errorf("got %v %v", got, err)
	}
	if empty, err := LoadSecrets(filepath.Join(t.TempDir(), "none.json")); err != nil || len(empty) != 0 {
		t.Errorf("missing file: %v %v", empty, err)
	}
}

func TestEditablePath_DeniesSensitiveRoots(t *testing.T) {
	for _, ok := range []string{"/www/wwwroot", "/home/sab/apps", "/srv/app/logs", "/var/backups", "/etc/nginx/conf.d"} {
		if err := EditablePath(ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"/", "/home", "/home/sab", "/root", "/root/x", "/proc/1", "/sys", "/home/sab/.ssh", "/srv/.git/objects", "/run/vpswatch", "/boot"} {
		if EditablePath(bad) == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	s := Default().Settings()
	s.Checks.BackupDirs, s.Files.ExtraRoots = []string{"/backup"}, []string{"/data"}
	if got := s.EditablePaths(); len(got) != 5 {
		t.Errorf("editable paths %v", got)
	}
}

func TestChatScopes_DefaultWhenMissingAndKeptWhenEmptied(t *testing.T) {
	c := Default().WithSettings(Settings{AI: AI{Model: "claude-opus-5-5"}})
	if !c.AI.ChatAllows(ChatScopeSummary) || c.AI.ChatAllows(ChatScopeProcesses) || c.AI.ChatAllows(ChatScopeSecurity) {
		t.Errorf("an old settings file should get the default scopes: %v", c.AI.ChatScopes)
	}
	none := Default().WithSettings(Settings{AI: AI{Model: "claude-opus-5-5", ChatScopes: []string{}}})
	if len(none.AI.ChatScopes) != 0 {
		t.Errorf("turning every scope off was undone: %v", none.AI.ChatScopes)
	}
	dir := t.TempDir()
	file := filepath.Join(dir, SettingsFile)
	if err := SaveSettings(file, none.Settings()); err != nil {
		t.Fatal(err)
	}
	back, _, err := LoadSettings(file)
	if err != nil || back.AI.ChatScopes == nil || len(back.AI.ChatScopes) != 0 {
		t.Errorf("empty scopes after a save and load: %#v %v", back.AI.ChatScopes, err)
	}
}

func TestValidate_Watches(t *testing.T) {
	ok := model.Watch{ID: "w1", Target: "app:pm2:api", Metric: model.WatchCPUPct, Op: model.WatchAbove, Value: 80, For: 5 * time.Minute, Severity: model.SeverityWarning}
	c := Default()
	c.Watches = []model.Watch{ok, {ID: "w2", Target: "project:shop", Metric: model.WatchDown, Severity: model.SeverityCritical}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := map[string]func(w *model.Watch){
		"no target kind": func(w *model.Watch) { w.Target = "pm2:api" },
		"unknown metric": func(w *model.Watch) { w.Metric = "disk" },
		"no op":          func(w *model.Watch) { w.Op = "" },
		"over 100%":      func(w *model.Watch) { w.Value = 101 },
		"too long":       func(w *model.Watch) { w.For = 25 * time.Hour },
		"bad severity":   func(w *model.Watch) { w.Severity = "loud" },
		"control chars":  func(w *model.Watch) { w.ID = "a\nb" },
		"down with op":   func(w *model.Watch) { w.Metric = model.WatchDown },
		"half a minute":  func(w *model.Watch) { w.For = 90 * time.Second },
	}
	for name, change := range bad {
		w := ok
		change(&w)
		c.Watches = []model.Watch{w}
		if c.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	c.Watches = []model.Watch{ok, ok}
	if c.Validate() == nil {
		t.Error("a repeated id was accepted")
	}
	twin := ok
	twin.ID = "w9"
	c.Watches = []model.Watch{ok, twin}
	if c.Validate() == nil {
		t.Error("the same rule twice was accepted")
	}
}
