package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/alert"
	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	notifyStateFile = "notify-state.json"
	legacyTelegram  = "telegram"
	restartCommand  = "sudo systemctl restart vpswatch-agent"
)

var errNoStateDir = errors.New("settings cannot be saved: agent.state_dir is empty or not writable")

func (a *agent) conf() config.Config { return *a.live.Load() }

func (a *agent) stateFile(name string) string {
	if a.cfg.Agent.StateDir == "" {
		return ""
	}
	return filepath.Join(a.cfg.Agent.StateDir, name)
}

func (a *agent) secrets() config.Secrets {
	file := a.stateFile(config.SecretsFile)
	if file == "" {
		return config.Secrets{}
	}
	s, err := config.LoadSecrets(file)
	if err != nil {
		slog.Warn("channel secrets unreadable", "err", err)
	}
	return s
}

func legacyTelegramChannel(c config.Config) (config.Channel, string, bool) {
	t := c.Alerts.Telegram
	if !t.Enabled {
		return config.Channel{}, "", false
	}
	for _, ch := range c.Alerts.Channels {
		if ch.Type == config.ChannelTelegram {
			return config.Channel{}, "", false
		}
	}
	fi, err := os.Stat(t.CredentialFile)
	if err != nil || fi.Mode().Perm()&0o007 != 0 {
		slog.Error("telegram alerts from config.yaml disabled: the credential file is missing or readable by others", "file", t.CredentialFile)
		return config.Channel{}, "", false
	}
	b, err := os.ReadFile(t.CredentialFile)
	if err != nil {
		return config.Channel{}, "", false
	}
	return config.Channel{ID: legacyTelegram, Type: config.ChannelTelegram, Name: "Telegram", Enabled: true, ChatID: t.ChatID}, strings.TrimSpace(string(b)), true
}

func (a *agent) dispatchOptions(c config.Config, secrets config.Secrets) alert.Options {
	host, _ := os.Hostname()
	o := alert.Options{Host: host, Language: c.Language, MinSeverity: c.Alerts.MinSeverity, Cooldown: c.Alerts.Cooldown, MaxPerHour: c.Alerts.MaxPerHour}
	add := func(ch config.Channel, secret string) {
		t := alert.Target{Channel: ch}
		if secret != "" {
			s, err := alert.NewSender(ch, secret, c.Alerts.Telegram.APIURL, a.httpClient)
			if err != nil {
				slog.Warn("notification channel not usable", "channel", ch.ID, "err", err)
			} else {
				t.Sender = s
			}
		}
		o.Targets = append(o.Targets, t)
	}
	for _, ch := range c.Alerts.Channels {
		add(ch, secrets[ch.ID])
	}
	if ch, secret, ok := legacyTelegramChannel(c); ok {
		add(ch, secret)
	}
	return o
}

type lockedView struct {
	Mode       string `json:"mode"`
	Listen     string `json:"listen"`
	PublicURL  string `json:"public_url"`
	ConfigPath string `json:"config_path"`
	StateDir   string `json:"state_dir"`
	StorePath  string `json:"store_path"`
}

type settingsView struct {
	Settings       config.Settings       `json:"settings"`
	Revision       string                `json:"revision"`
	Locked         lockedView            `json:"locked"`
	Channels       []model.ChannelStatus `json:"channels"`
	InsightKinds   []string              `json:"insight_kinds"`
	Writable       bool                  `json:"writable"`
	NeedsRestart   bool                  `json:"needs_restart"`
	RestartCommand string                `json:"restart_command"`
}

var insightKinds = []string{
	analyze.InsightBrokenSites, analyze.InsightStoppedApps, analyze.InsightStoppedUnit, analyze.InsightFailedUnits, analyze.InsightUnusedApps, analyze.InsightDiskFilling,
	analyze.InsightDiskWaste, analyze.InsightPressure, analyze.InsightNotifyFail, analyze.RuleMemoryLeak, analyze.RuleCPUSpin, analyze.RuleFDLeak,
	analyze.RuleCrashLoop, analyze.RuleStarved, analyze.InsightSiteDown, analyze.InsightSiteDNS, analyze.InsightCertExpiring, analyze.InsightCertProblem,
	analyze.InsightExposed, analyze.InsightSSHPassword, analyze.InsightSSHRoot, analyze.InsightSSHNewLogin, analyze.InsightUpdates, analyze.InsightEOL,
	analyze.InsightNoBackup, analyze.InsightHygiene, analyze.InsightSlowQueries, model.EventIncidentOpened, model.EventAgentUpdated, model.EventSettingsChanged,
	model.EventProcessKilled, model.EventAccountAdded, analyze.InsightRecurring, analyze.InsightWatch,
}

func (a *agent) settingsView() settingsView {
	c := a.conf()
	s := c.Settings()
	secrets := a.secrets()
	s.Alerts.Channels = append([]config.Channel{}, s.Alerts.Channels...)
	for n := range s.Alerts.Channels {
		s.Alerts.Channels[n].SecretSet = secrets[s.Alerts.Channels[n].ID] != ""
		s.Alerts.Channels[n].Secret = ""
	}
	s.AI.KeySet, s.AI.Key = secrets[config.AISecretID] != "", ""
	return settingsView{
		Settings: s, Revision: a.revision(), Channels: a.dispatch.Status(), InsightKinds: insightKinds,
		Locked:         lockedView{Mode: c.Web.Mode(), Listen: c.Web.Listen, PublicURL: c.Web.PublicURL, ConfigPath: config.Path(), StateDir: c.Agent.StateDir, StorePath: c.Store.Path},
		Writable:       a.stateFile(config.SettingsFile) != "",
		NeedsRestart:   a.cfg.NeedsRestart(c),
		RestartCommand: restartCommand,
	}
}

func changedKeys(old, next config.Settings, secretsChanged []string) []string {
	var out []string
	ov, nv := reflect.ValueOf(old), reflect.ValueOf(next)
	for i := 0; i < ov.NumField(); i++ {
		if !reflect.DeepEqual(ov.Field(i).Interface(), nv.Field(i).Interface()) {
			out = append(out, strings.Split(ov.Type().Field(i).Tag.Get("json"), ",")[0])
		}
	}
	for _, id := range secretsChanged {
		if id == config.AISecretID {
			out = append(out, "ai.key")
			continue
		}
		out = append(out, "alerts.channels."+id+".secret")
	}
	sort.Strings(out)
	return out
}

var errStaleSettings = errors.New("settings: changed since they were loaded")

func (a *agent) revision() string {
	return fmt.Sprintf("%x-%d", a.startedAt.Unix(), a.settingsRev.Load())
}

func (a *agent) saveSettings(next config.Settings, revision, actor string) (settingsView, error) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if revision != "" && revision != a.revision() {
		return settingsView{}, ipc.Conflict(errStaleSettings)
	}
	return a.saveLocked(next, actor)
}

func (a *agent) checkEditablePaths(next, old config.Settings) error {
	known := map[string]bool{}
	for _, p := range old.EditablePaths() {
		known[p] = true
	}
	for _, p := range next.EditablePaths() {
		if known[p] {
			continue
		}
		if err := config.EditablePath(p); err != nil {
			return err
		}
		if dir := a.cfg.Agent.StateDir; dir != "" && (p == dir || strings.HasPrefix(p, dir+"/")) {
			return fmt.Errorf("config: %s is where vpswatch keeps its own files", p)
		}
		real, err := filepath.EvalSymlinks(filepath.Join(a.cfg.Agent.ProcRoot, p))
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(a.cfg.Agent.ProcRoot, real); err == nil && !strings.HasPrefix(rel, "..") {
			if err := config.EditablePath("/" + rel); err != nil {
				return fmt.Errorf("%s is a link: %w", p, err)
			}
		}
		if dir := a.cfg.Agent.StateDir; dir != "" && (real == dir || strings.HasPrefix(real, dir+"/")) {
			return fmt.Errorf("config: %s is where vpswatch keeps its own files", p)
		}
	}
	return nil
}

func (a *agent) saveLocked(next config.Settings, actor string) (settingsView, error) {
	file := a.stateFile(config.SettingsFile)
	if file == "" {
		return settingsView{}, errNoStateDir
	}
	secrets := a.secrets()
	keep := config.Secrets{}
	var secretsChanged []string
	for n := range next.Alerts.Channels {
		ch := &next.Alerts.Channels[n]
		switch {
		case ch.Secret != "":
			if err := config.ValidateSecret(ch.Type, ch.Secret); err != nil {
				return settingsView{}, ipc.Invalid(fmt.Errorf("channel %s: %w", ch.ID, err))
			}
			keep[ch.ID] = ch.Secret
			if secrets[ch.ID] != ch.Secret {
				secretsChanged = append(secretsChanged, ch.ID)
			}
		case secrets[ch.ID] != "":
			if config.ValidateSecret(ch.Type, secrets[ch.ID]) == nil {
				keep[ch.ID] = secrets[ch.ID]
			} else {
				secretsChanged = append(secretsChanged, ch.ID)
			}
		}
		ch.Secret, ch.SecretSet = "", false
	}
	switch {
	case next.AI.Key != "":
		if err := config.ValidateAIKey(next.AI.Key); err != nil {
			return settingsView{}, ipc.Invalid(err)
		}
		keep[config.AISecretID] = next.AI.Key
		if secrets[config.AISecretID] != next.AI.Key {
			secretsChanged = append(secretsChanged, config.AISecretID)
		}
	case secrets[config.AISecretID] != "":
		keep[config.AISecretID] = secrets[config.AISecretID]
	}
	next.AI.Key, next.AI.KeySet = "", false
	for id := range secrets {
		if _, ok := keep[id]; !ok {
			secretsChanged = append(secretsChanged, id)
		}
	}
	old := a.conf()
	merged := a.base.WithSettings(next)
	if err := merged.Validate(); err != nil {
		return settingsView{}, ipc.Invalid(err)
	}
	if err := a.checkEditablePaths(merged.Settings(), old.Settings()); err != nil {
		return settingsView{}, ipc.Invalid(err)
	}
	keys := changedKeys(old.Settings(), merged.Settings(), secretsChanged)
	if len(keys) == 0 {
		return a.settingsView(), nil
	}
	if err := config.SaveSecrets(a.stateFile(config.SecretsFile), keep); err != nil {
		return settingsView{}, err
	}
	if err := config.SaveSettings(file, merged.Settings()); err != nil {
		return settingsView{}, err
	}
	a.settingsRev.Add(1)
	a.emitSettingsChanged(actor, keys)
	a.applySettings(merged, keep)
	return a.settingsView(), nil
}

func (a *agent) applySettings(next config.Config, secrets config.Secrets) {
	a.live.Store(&next)
	sc := spikeConfig(next.Spike)
	a.pendingSpike.Store(&sc)
	a.dispatch.Configure(a.dispatchOptions(next, secrets))
}

func (a *agent) emitSettingsChanged(actor string, keys []string) {
	list := strings.Join(keys, ", ")
	e := model.Event{At: time.Now(), Kind: model.EventSettingsChanged, Severity: model.SeverityWarning, GroupKey: actor,
		Detail: "settings changed by " + actor + ": " + list,
		Text:   model.Text{AR: "تغيّرت إعدادات vpswatch (" + list + "). إن لم تكن أنت من غيّرها، راجع الجلسات المفتوحة.", EN: "vpswatch settings changed (" + list + "). If this was not you, review the open sessions."}}
	a.dispatch.Announce(e)
	a.emit(e)
}

func (a *agent) resetSettings(actor string) (settingsView, error) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	file := a.stateFile(config.SettingsFile)
	if file == "" {
		return settingsView{}, errNoStateDir
	}
	for _, f := range []string{file, a.stateFile(config.SecretsFile)} {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return settingsView{}, fmt.Errorf("settings: %w", err)
		}
	}
	a.settingsRev.Add(1)
	a.emitSettingsChanged(actor, []string{"reset"})
	a.applySettings(a.base, config.Secrets{})
	return a.settingsView(), nil
}

type settingsParams struct {
	Settings config.Settings `json:"settings"`
	Revision string          `json:"revision"`
	Actor    string          `json:"actor"`
}

type channelParams struct {
	ID string `json:"id"`
}

type ignoreParams struct {
	ID     string `json:"id"`
	Days   int    `json:"days"`
	Note   string `json:"note"`
	Remove bool   `json:"remove"`
	Actor  string `json:"actor"`
}

func actorOf(s string) string {
	s = model.PlainText(s, 32)
	if s == "" {
		return "local"
	}
	return s
}

func (a *agent) ignoreInsight(p ignoreParams) (settingsView, error) {
	if p.ID == "" || p.Days < 0 || p.Days > 3650 {
		return settingsView{}, ipc.Invalid(errors.New("settings: ignore needs an insight id and 0 to 3650 days"))
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	s := a.conf().Settings()
	var list []config.Ignore
	for _, ig := range s.Insights.Ignored {
		if ig.ID != p.ID && (ig.Until.IsZero() || ig.Until.After(time.Now())) {
			list = append(list, ig)
		}
	}
	if !p.Remove {
		ig := config.Ignore{ID: p.ID, Note: p.Note}
		if p.Days > 0 {
			ig.Until = time.Now().Add(time.Duration(p.Days) * 24 * time.Hour).UTC().Truncate(time.Second)
		}
		list = append(list, ig)
	}
	s.Insights.Ignored = list
	s.Alerts.Channels = append([]config.Channel{}, s.Alerts.Channels...)
	return a.saveLocked(s, actorOf(p.Actor))
}

func (a *agent) settingsHandlers(h map[string]ipc.Handler) {
	h[ipc.MethodSettingsSet] = func(_ context.Context, raw json.RawMessage) (any, error) {
		var p settingsParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.saveSettings(p.Settings, p.Revision, actorOf(p.Actor))
	}
	h[ipc.MethodSettingsReset] = func(_ context.Context, raw json.RawMessage) (any, error) {
		var p settingsParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.resetSettings(actorOf(p.Actor))
	}
	h[ipc.MethodChannelTest] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p channelParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		if err := a.dispatch.Test(ctx, p.ID); err != nil {
			return map[string]any{"ok": false, "error": strings.TrimPrefix(err.Error(), "alert: ")}, nil
		}
		return map[string]any{"ok": true}, nil
	}
	h[ipc.MethodInsightIgnore] = func(_ context.Context, raw json.RawMessage) (any, error) {
		var p ignoreParams
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.ignoreInsight(p)
	}
}
