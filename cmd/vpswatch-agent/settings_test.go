package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

const fakeHook = "https://discord.com/api/webhooks/1/example"

func settingsAgent(t *testing.T) (*agent, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Agent.StateDir, cfg.Agent.ProcRoot, cfg.Store.Path = filepath.Join(dir, "state"), filepath.Join(dir, "root"), ""
	cfg.Agent.SignaturesPath = filepath.Join(dir, "none.yaml")
	a, err := newAgent(cfg, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return a, cfg.Agent.StateDir
}

func lastEvent(t *testing.T, a *agent) model.Event {
	t.Helper()
	select {
	case e := <-a.eventCh:
		return e
	case <-time.After(time.Second):
		t.Fatal("no event emitted")
		return model.Event{}
	}
}

func TestSaveSettings_StoresSecretsApartAndAppliesLive(t *testing.T) {
	a, dir := settingsAgent(t)
	s := a.conf().Settings()
	s.Language = "en"
	s.Spike.ThresholdPct = 91
	s.Files.WatchPaths = []string{"/etc", "/www/wwwroot"}
	s.Alerts.Channels = []config.Channel{{ID: "team", Type: config.ChannelDiscord, Name: "Team", Enabled: true, Secret: fakeHook}}
	view, err := a.saveSettings(s, "", "sess-ab12")
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(view)
	if strings.Contains(string(out), fakeHook) || !view.Settings.Alerts.Channels[0].SecretSet || view.Settings.Alerts.Channels[0].Secret != "" {
		t.Errorf("the secret came back in the view: %s", out)
	}
	if !view.NeedsRestart || !view.Writable || view.Locked.Mode != "ssh" {
		t.Errorf("view flags %+v", view)
	}
	settings, _ := os.ReadFile(filepath.Join(dir, config.SettingsFile))
	secrets, _ := os.ReadFile(filepath.Join(dir, config.SecretsFile))
	if strings.Contains(string(settings), fakeHook) || !strings.Contains(string(secrets), fakeHook) {
		t.Errorf("secret placement: settings=%q secrets=%q", settings, secrets)
	}
	if a.conf().Language != "en" || a.pendingSpike.Load() == nil || a.pendingSpike.Load().ThresholdPct != 91 {
		t.Error("settings were not applied to the running agent")
	}
	if st := a.dispatch.Status(); len(st) != 1 || st[0].ID != "team" {
		t.Errorf("dispatcher targets %+v", st)
	}
	e := lastEvent(t, a)
	if e.Kind != model.EventSettingsChanged || !strings.Contains(e.Detail, "sess-ab12") || !strings.Contains(e.Detail, "alerts.channels.team.secret") || strings.Contains(e.Detail+e.Text.AR, "discord.com") {
		t.Errorf("event %+v", e)
	}
	again := a.conf().Settings()
	again.Alerts.Channels = append([]config.Channel{}, again.Alerts.Channels...)
	again.Alerts.Channels[0].Name = "Renamed"
	if _, err := a.saveSettings(again, "", "local"); err != nil {
		t.Fatal(err)
	}
	if got := a.secrets()["team"]; got != fakeHook {
		t.Errorf("saving without a secret dropped the stored one: %q", got)
	}
	lastEvent(t, a)
	again.Alerts.Channels = nil
	if _, err := a.saveSettings(again, "", "local"); err != nil {
		t.Fatal(err)
	}
	if len(a.secrets()) != 0 {
		t.Error("the secret of a deleted channel was kept")
	}
}

func TestSaveSettings_RejectsBadInputWithoutWriting(t *testing.T) {
	a, dir := settingsAgent(t)
	bad := a.conf().Settings()
	bad.Alerts.Channels = []config.Channel{{ID: "x", Type: config.ChannelDiscord, Enabled: true, Secret: "https://169.254.169.254/latest"}}
	if _, err := a.saveSettings(bad, "", "local"); err == nil {
		t.Fatal("a discord channel pointing at another host was saved")
	}
	bad = a.conf().Settings()
	bad.Files.WatchPaths = []string{"../etc"}
	if _, err := a.saveSettings(bad, "", "local"); err == nil {
		t.Fatal("a relative watch path was saved")
	}
	if _, err := os.Stat(filepath.Join(dir, config.SettingsFile)); err == nil {
		t.Error("a rejected save left a settings file")
	}
	select {
	case e := <-a.eventCh:
		t.Errorf("a rejected save emitted %+v", e)
	default:
	}
}

func TestIgnoreAndReset(t *testing.T) {
	a, dir := settingsAgent(t)
	if _, err := a.ignoreInsight(ignoreParams{ID: "unused_apps", Days: 30, Note: "known"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if !a.conf().Insights.IgnoredAt(now)["unused_apps"] || a.conf().Insights.IgnoredAt(now.Add(31 * 24 * time.Hour))["unused_apps"] {
		t.Errorf("ignore list %+v", a.conf().Insights.Ignored)
	}
	if _, err := a.ignoreInsight(ignoreParams{ID: "unused_apps", Remove: true}); err != nil || len(a.conf().Insights.Ignored) != 0 {
		t.Errorf("remove: %v %+v", err, a.conf().Insights.Ignored)
	}
	if _, err := a.ignoreInsight(ignoreParams{ID: "", Days: 1}); err == nil {
		t.Error("an empty id was accepted")
	}
	s := a.conf().Settings()
	s.Language = "en"
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Fatal(err)
	}
	view, err := a.resetSettings("local")
	if err != nil || view.Settings.Language != "ar" || a.conf().Language != "ar" {
		t.Fatalf("reset: %v %+v", err, view.Settings)
	}
	if _, err := os.Stat(filepath.Join(dir, config.SettingsFile)); err == nil {
		t.Error("reset left the overlay file")
	}
}

func TestSaveSettings_RefusesSensitivePathsAndWarnsOldChannels(t *testing.T) {
	a, dir := settingsAgent(t)
	for _, bad := range []string{"/", "/root/.ssh", "/home/sab", "/home/sab/.pm2", "/proc/1", dir} {
		s := a.conf().Settings()
		s.Files.WatchPaths = append([]string{}, s.Files.WatchPaths...)
		s.Files.WatchPaths = append(s.Files.WatchPaths, bad)
		if _, err := a.saveSettings(s, "", "local"); err == nil {
			t.Errorf("%s was accepted as a watch path", bad)
		}
	}
	link := filepath.Join(a.cfg.Agent.ProcRoot, "srv", "innocent")
	if err := os.MkdirAll(filepath.Join(a.cfg.Agent.ProcRoot, "root", "secrets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(a.cfg.Agent.ProcRoot, "root", "secrets"), link); err != nil {
		t.Fatal(err)
	}
	s := a.conf().Settings()
	s.Checks.BackupDirs = []string{"/srv/innocent"}
	if _, err := a.saveSettings(s, "", "local"); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("a link into /root was accepted: %v", err)
	}
	s = a.conf().Settings()
	s.Files.ExtraRoots = []string{"/www/wwwroot/shop"}
	if _, err := a.saveSettings(s, "", "local"); err != nil {
		t.Errorf("an ordinary path was refused: %v", err)
	}
	if e := lastEvent(t, a); e.Severity != model.SeverityWarning || !strings.Contains(e.Text.AR, "الجلسات") {
		t.Errorf("settings event %+v", e)
	}
}

func TestSaveSettings_RefusesAStaleRevision(t *testing.T) {
	a, _ := settingsAgent(t)
	first := a.settingsView()
	s := a.conf().Settings()
	s.Language = "en"
	view, err := a.saveSettings(s, first.Revision, "tab-a")
	if err != nil {
		t.Fatal(err)
	}
	lastEvent(t, a)
	if view.Revision == first.Revision {
		t.Fatal("a save did not move the revision")
	}
	stale := a.conf().Settings()
	stale.Spike.ThresholdPct = 77
	if _, err := a.saveSettings(stale, first.Revision, "tab-b"); !errors.Is(err, ipc.ErrConflict) {
		t.Fatalf("a save built on old settings was accepted: %v", err)
	}
	if a.conf().Spike.ThresholdPct == 77 {
		t.Error("the stale save was applied")
	}
	if _, err := a.saveSettings(stale, view.Revision, "tab-b"); err != nil {
		t.Errorf("a save on the current revision failed: %v", err)
	}
}
