package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	SettingsFile = "settings.yaml"
	SecretsFile  = "secrets.json" // allow-secret

	ChannelTelegram = "telegram"
	ChannelDiscord  = "discord"
	ChannelSlack    = "slack"
	ChannelWebhook  = "webhook"

	maxChannels = 16
	maxPaths    = 32
	maxIgnored  = 500
	maxProjects = 100
	maxWatches  = 50
)

type Insights struct {
	UnusedAfterDays int      `yaml:"unused_after_days" json:"unused_after_days"`
	Ignored         []Ignore `yaml:"ignored" json:"ignored"`
}

type Ignore struct {
	ID    string    `yaml:"id" json:"id"`
	Until time.Time `yaml:"until" json:"until"`
	Note  string    `yaml:"note" json:"note,omitempty"`
}

func (i Insights) IgnoredAt(now time.Time) map[string]bool {
	out := map[string]bool{}
	for _, ig := range i.Ignored {
		if ig.Until.IsZero() || ig.Until.After(now) {
			out[ig.ID] = true
		}
	}
	return out
}

type Checks struct {
	Sites      bool     `yaml:"sites" json:"sites"`
	BackupDirs []string `yaml:"backup_dirs" json:"backup_dirs"`
}

type AI struct {
	Enabled      bool     `yaml:"enabled" json:"enabled"`
	Model        string   `yaml:"model" json:"model"`
	PrivatePaths []string `yaml:"private_paths" json:"private_paths"`
	ChatScopes   []string `yaml:"chat_scopes" json:"chat_scopes"`
	KeySet       bool     `yaml:"-" json:"key_set"`
	Key          string   `yaml:"-" json:"key,omitempty"`
}

const AISecretID = "_ai"

const (
	ChatScopeSummary   = "summary"
	ChatScopeApps      = "apps"
	ChatScopeIncidents = "incidents"
	ChatScopeEvents    = "events"
	ChatScopeSecurity  = "security"
	ChatScopeAppErrors = "app_errors"
	ChatScopeProcesses = "processes"
)

var ChatScopes = []string{ChatScopeSummary, ChatScopeApps, ChatScopeIncidents, ChatScopeEvents, ChatScopeSecurity, ChatScopeAppErrors, ChatScopeProcesses}

func DefaultChatScopes() []string {
	return []string{ChatScopeSummary, ChatScopeApps, ChatScopeIncidents, ChatScopeEvents}
}

func (a AI) ChatAllows(scope string) bool {
	return slices.Contains(a.ChatScopes, scope)
}

type Project struct {
	Name string   `yaml:"name" json:"name"`
	Apps []string `yaml:"apps" json:"apps"`
}

type Channel struct {
	ID          string   `yaml:"id" json:"id"`
	Type        string   `yaml:"type" json:"type"`
	Name        string   `yaml:"name" json:"name"`
	Enabled     bool     `yaml:"enabled" json:"enabled"`
	MinSeverity string   `yaml:"min_severity" json:"min_severity"`
	Kinds       []string `yaml:"kinds" json:"kinds"`
	Language    string   `yaml:"language" json:"language"`
	QuietFrom   string   `yaml:"quiet_from" json:"quiet_from"`
	QuietTo     string   `yaml:"quiet_to" json:"quiet_to"`
	ChatID      string   `yaml:"chat_id" json:"chat_id"`
	SecretSet   bool     `yaml:"-" json:"secret_set"`
	Secret      string   `yaml:"-" json:"secret,omitempty"`
}

type Digest struct {
	Enabled bool `yaml:"enabled" json:"enabled"`
	Weekday int  `yaml:"weekday" json:"weekday"`
	Hour    int  `yaml:"hour" json:"hour"`
}

type AlertSettings struct {
	MinSeverity string        `yaml:"min_severity" json:"min_severity"`
	Cooldown    time.Duration `yaml:"cooldown" json:"cooldown_ns"`
	MaxPerHour  int           `yaml:"max_per_hour" json:"max_per_hour"`
	Channels    []Channel     `yaml:"channels" json:"channels"`
	Digest      Digest        `yaml:"digest" json:"digest"`
}

type FileSettings struct {
	ExtraRoots []string      `yaml:"extra_roots" json:"extra_roots"`
	WatchPaths []string      `yaml:"watch_paths" json:"watch_paths"`
	AuditEvery time.Duration `yaml:"audit_every" json:"audit_every_ns"`
}

type Settings struct {
	Language  string        `yaml:"language" json:"language"`
	Onboarded bool          `yaml:"onboarded" json:"onboarded"`
	Spike     Spike         `yaml:"spike" json:"spike"`
	Alerts    AlertSettings `yaml:"alerts" json:"alerts"`
	Files     FileSettings  `yaml:"files" json:"files"`
	Inventory Inventory     `yaml:"inventory" json:"inventory"`
	Insights  Insights      `yaml:"insights" json:"insights"`
	Projects  []Project     `yaml:"projects" json:"projects"`
	Watches   []model.Watch `yaml:"watches" json:"watches"`
	Update    Update        `yaml:"update" json:"update"`
	Checks    Checks        `yaml:"checks" json:"checks"`
	AI        AI            `yaml:"ai" json:"ai"`
}

func (c Config) Settings() Settings {
	return Settings{
		Language: c.Language, Onboarded: c.Onboarded, Spike: c.Spike,
		Alerts:    AlertSettings{MinSeverity: c.Alerts.MinSeverity, Cooldown: c.Alerts.Cooldown, MaxPerHour: c.Alerts.MaxPerHour, Channels: c.Alerts.Channels, Digest: c.Alerts.Digest},
		Files:     FileSettings{ExtraRoots: c.Files.ExtraRoots, WatchPaths: c.Files.WatchPaths, AuditEvery: c.Files.AuditEvery},
		Inventory: c.Inventory, Insights: c.Insights, Projects: c.Projects, Watches: c.Watches, Update: c.Update, Checks: c.Checks, AI: c.AI,
	}
}

func (c Config) WithSettings(s Settings) Config {
	c.Language, c.Onboarded, c.Spike = s.Language, s.Onboarded, s.Spike
	c.Alerts.MinSeverity, c.Alerts.Cooldown, c.Alerts.MaxPerHour = s.Alerts.MinSeverity, s.Alerts.Cooldown, s.Alerts.MaxPerHour
	c.Alerts.Channels, c.Alerts.Digest = s.Alerts.Channels, s.Alerts.Digest
	c.Files.ExtraRoots, c.Files.WatchPaths, c.Files.AuditEvery = s.Files.ExtraRoots, s.Files.WatchPaths, s.Files.AuditEvery
	c.Inventory, c.Insights, c.Projects, c.Update, c.Checks, c.AI = s.Inventory, s.Insights, s.Projects, s.Update, s.Checks, s.AI
	c.Watches = s.Watches
	c.AI.Key, c.AI.KeySet = "", false
	if c.AI.ChatScopes == nil {
		c.AI.ChatScopes = DefaultChatScopes()
	}
	return c
}

func (c Config) NeedsRestart(next Config) bool {
	a, b := c.Settings(), next.Settings()
	return !sameStrings(a.Files.ExtraRoots, b.Files.ExtraRoots) || !sameStrings(a.Files.WatchPaths, b.Files.WatchPaths) || a.Files.AuditEvery != b.Files.AuditEvery ||
		a.Inventory.Panel != b.Inventory.Panel || !sameStrings(a.Inventory.NginxConfDirs, b.Inventory.NginxConfDirs)
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

var (
	channelIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	kindRe      = regexp.MustCompile(`^[a-z][a-z_]{0,39}$`)
	clockRe     = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	modelRe     = regexp.MustCompile(`^claude-[a-z0-9-]{3,60}$`)
	aiKeyRe     = regexp.MustCompile(`^sk-ant-[A-Za-z0-9_-]{20,300}$`)
	chatIDRe    = regexp.MustCompile(`^-?[0-9]{1,20}$|^@[A-Za-z0-9_]{5,32}$`)
)

func validSeverity(s string, allowEmpty bool) bool {
	return (allowEmpty && s == "") || s == model.SeverityInfo || s == model.SeverityWarning || s == model.SeverityCritical
}

func validLanguage(s string, allowEmpty bool) bool {
	return (allowEmpty && s == "") || s == "ar" || s == "en"
}

func plain(s string, limit int) bool {
	return s != "" && len(s) <= limit && model.PlainText(s, limit) == s
}

func validPaths(what string, list []string) error {
	if len(list) > maxPaths {
		return fmt.Errorf("config: %s has more than %d paths", what, maxPaths)
	}
	for _, p := range list {
		if !plain(p, 256) || !strings.HasPrefix(p, "/") || path.Clean(p) != p {
			return fmt.Errorf("config: %s: %q must be a clean absolute path", what, p)
		}
	}
	return nil
}

func (c Channel) validate() error {
	switch {
	case !channelIDRe.MatchString(c.ID):
		return fmt.Errorf("config: channel id %q must be lowercase letters, digits and dashes", c.ID)
	case c.Type != ChannelTelegram && c.Type != ChannelDiscord && c.Type != ChannelSlack && c.Type != ChannelWebhook:
		return fmt.Errorf("config: channel %s: type must be telegram, discord, slack or webhook", c.ID)
	case c.Name != "" && !plain(c.Name, 64):
		return fmt.Errorf("config: channel %s: name must be plain text up to 64 bytes", c.ID)
	case !validSeverity(c.MinSeverity, true):
		return fmt.Errorf("config: channel %s: min_severity must be info, warning or critical", c.ID)
	case !validLanguage(c.Language, true):
		return fmt.Errorf("config: channel %s: language must be ar or en", c.ID)
	case (c.QuietFrom == "") != (c.QuietTo == ""):
		return fmt.Errorf("config: channel %s: quiet_from and quiet_to go together", c.ID)
	case c.QuietFrom != "" && (!clockRe.MatchString(c.QuietFrom) || !clockRe.MatchString(c.QuietTo)):
		return fmt.Errorf("config: channel %s: quiet hours must look like 23:00", c.ID)
	case c.Type == ChannelTelegram && c.Enabled && !chatIDRe.MatchString(c.ChatID):
		return fmt.Errorf("config: channel %s: telegram needs a numeric chat_id or @channel", c.ID)
	case c.Type != ChannelTelegram && c.ChatID != "":
		return fmt.Errorf("config: channel %s: chat_id is for telegram only", c.ID)
	case len(c.Kinds) > 32:
		return fmt.Errorf("config: channel %s: too many kinds", c.ID)
	}
	for _, k := range c.Kinds {
		if !kindRe.MatchString(k) {
			return fmt.Errorf("config: channel %s: %q is not an insight kind", c.ID, k)
		}
	}
	return nil
}

func (c Config) validateSettings() error {
	switch {
	case !validLanguage(c.Language, false):
		return errors.New("config: language must be ar or en")
	case c.Spike.MinPct < 0 || c.Spike.MinPct > 100 || c.Spike.DeltaPct < 0 || c.Spike.DeltaPct > 100 || c.Spike.HysteresisPct < 0 || c.Spike.HysteresisPct > 50:
		return errors.New("config: spike percentages are out of range")
	case c.Spike.Sustain < time.Second || c.Spike.Sustain > 10*time.Minute || c.Spike.Recover < time.Second || c.Spike.Recover > 10*time.Minute:
		return errors.New("config: spike.sustain and spike.recover must be between 1s and 10m")
	case c.Alerts.Cooldown < time.Minute || c.Alerts.Cooldown > 24*time.Hour:
		return errors.New("config: alerts.cooldown must be between 1m and 24h")
	case c.Alerts.MaxPerHour < 1 || c.Alerts.MaxPerHour > 1000:
		return errors.New("config: alerts.max_per_hour must be between 1 and 1000")
	case len(c.Alerts.Channels) > maxChannels:
		return fmt.Errorf("config: at most %d notification channels", maxChannels)
	case c.Alerts.Digest.Weekday < 0 || c.Alerts.Digest.Weekday > 6 || c.Alerts.Digest.Hour < 0 || c.Alerts.Digest.Hour > 23:
		return errors.New("config: alerts.digest needs weekday 0-6 and hour 0-23")
	case c.Insights.UnusedAfterDays < 1 || c.Insights.UnusedAfterDays > 365:
		return errors.New("config: insights.unused_after_days must be between 1 and 365")
	case len(c.Insights.Ignored) > maxIgnored:
		return fmt.Errorf("config: at most %d ignored insights", maxIgnored)
	case len(c.Projects) > maxProjects:
		return fmt.Errorf("config: at most %d projects", maxProjects)
	case !modelRe.MatchString(c.AI.Model):
		return errors.New("config: ai.model must be a Claude model id such as claude-opus-5-5")
	}
	scopes := map[string]bool{}
	for _, sc := range c.AI.ChatScopes {
		if !slices.Contains(ChatScopes, sc) || scopes[sc] {
			return fmt.Errorf("config: ai.chat_scopes has an unknown or repeated scope %q", sc)
		}
		scopes[sc] = true
	}
	seen := map[string]bool{}
	for _, ch := range c.Alerts.Channels {
		if err := ch.validate(); err != nil {
			return err
		}
		if seen[ch.ID] {
			return fmt.Errorf("config: channel id %s is used twice", ch.ID)
		}
		seen[ch.ID] = true
	}
	for _, ig := range c.Insights.Ignored {
		if !plain(ig.ID, 256) || (ig.Note != "" && !plain(ig.Note, 200)) {
			return errors.New("config: an ignored insight has a bad id or note")
		}
	}
	names := map[string]bool{}
	for _, p := range c.Projects {
		if !plain(p.Name, 64) || names[p.Name] || len(p.Apps) > 200 {
			return fmt.Errorf("config: project %q needs a unique plain name and at most 200 apps", p.Name)
		}
		names[p.Name] = true
		for _, id := range p.Apps {
			if !plain(id, 256) {
				return fmt.Errorf("config: project %s has a bad app id", p.Name)
			}
		}
	}
	if len(c.Watches) > maxWatches {
		return fmt.Errorf("config: at most %d watches", maxWatches)
	}
	ids := map[string]bool{}
	rules := map[model.Watch]bool{}
	for _, w := range c.Watches {
		if err := ValidateWatch(w); err != nil {
			return err
		}
		rule := w
		rule.ID = ""
		if ids[w.ID] || rules[rule] {
			return fmt.Errorf("config: watch %s repeats an id or another watch", w.ID)
		}
		ids[w.ID], rules[rule] = true, true
	}
	for what, list := range map[string][]string{"files.extra_roots": c.Files.ExtraRoots, "files.watch_paths": c.Files.WatchPaths, "inventory.nginx_conf_dirs": c.Inventory.NginxConfDirs, "checks.backup_dirs": c.Checks.BackupDirs, "ai.private_paths": c.AI.PrivatePaths} {
		if err := validPaths(what, list); err != nil {
			return err
		}
	}
	return nil
}

func ValidateSecret(channelType, secret string) error {
	if len(secret) > 512 || model.PlainText(secret, 512) != secret || strings.ContainsAny(secret, " \t") {
		return errors.New("config: the secret has spaces or control characters, or is too long")
	}
	if channelType == ChannelTelegram {
		if !regexp.MustCompile(`^[0-9]{5,15}:[A-Za-z0-9_-]{20,64}$`).MatchString(secret) {
			return errors.New("config: that does not look like a Telegram bot credential")
		}
		return nil
	}
	u, err := url.Parse(secret)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return errors.New("config: the webhook address must be an https URL")
	}
	host := strings.ToLower(u.Hostname())
	switch channelType {
	case ChannelDiscord:
		if (host != "discord.com" && host != "discordapp.com") || !strings.HasPrefix(u.Path, "/api/webhooks/") || u.Port() != "" {
			return errors.New("config: a Discord webhook starts with https://discord.com/api/webhooks/")
		}
	case ChannelSlack:
		if host != "hooks.slack.com" || !strings.HasPrefix(u.Path, "/services/") || u.Port() != "" {
			return errors.New("config: a Slack webhook starts with https://hooks.slack.com/services/")
		}
	case ChannelWebhook:
	default:
		return errors.New("config: unknown channel type")
	}
	return nil
}

func ValidateAIKey(key string) error {
	if !aiKeyRe.MatchString(key) {
		return errors.New("config: that does not look like an Anthropic API key (it starts with sk-ant-)")
	}
	return nil
}

func LoadSettings(file string) (Settings, bool, error) {
	var s Settings
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return s, false, nil
	}
	if err != nil {
		return s, false, fmt.Errorf("config: read %s: %w", file, err)
	}
	if err := yaml.Unmarshal(b, &s); err != nil {
		return s, false, fmt.Errorf("config: parse %s: %w", file, err)
	}
	return s, true, nil
}

var deniedRoots = []string{"/proc", "/sys", "/dev", "/run", "/boot", "/root"}

func EditablePath(p string) error {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	switch {
	case p == "/" || p == "":
		return errors.New("config: the whole disk cannot be used as a path here")
	case parts[0] == "home" && len(parts) < 3:
		return fmt.Errorf("config: %s is too broad; pick a folder inside the user's home", p)
	}
	for _, d := range deniedRoots {
		if p == d || strings.HasPrefix(p, d+"/") {
			return fmt.Errorf("config: %s is under %s, which cannot be set from the dashboard", p, d)
		}
	}
	for _, part := range parts {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("config: %s goes through a hidden folder, which cannot be set from the dashboard", p)
		}
	}
	return nil
}

func (s Settings) EditablePaths() []string {
	var out []string
	for _, list := range [][]string{s.Files.ExtraRoots, s.Files.WatchPaths, s.Inventory.NginxConfDirs, s.Checks.BackupDirs} {
		out = append(out, list...)
	}
	return out
}

func WriteAtomic(file string, b []byte) error { return writeAtomic(file, b) }

func writeAtomic(file string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".vpswatch-*")
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: %w", err)
	}
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return os.Rename(tmp.Name(), file)
}

func SaveSettings(file string, s Settings) error {
	b, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return writeAtomic(file, b)
}

type Secrets map[string]string

func LoadSecrets(file string) (Secrets, error) {
	out := Secrets{}
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("config: read %s: %w", file, err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return Secrets{}, fmt.Errorf("config: parse %s: %w", file, err)
	}
	return out, nil
}

func SaveSecrets(file string, s Secrets) error {
	b, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return writeAtomic(file, b)
}

func LoadWithSettings(configPath string) (cfg Config, overlayErr, err error) {
	cfg, err = Load(configPath)
	if err != nil || cfg.Agent.StateDir == "" {
		return cfg, nil, err
	}
	file := filepath.Join(cfg.Agent.StateDir, SettingsFile)
	s, ok, err := LoadSettings(file)
	if err != nil {
		return cfg, err, nil
	}
	if !ok {
		return cfg, nil, nil
	}
	merged := cfg.WithSettings(s)
	if err := merged.Validate(); err != nil {
		return cfg, fmt.Errorf("config: %s is ignored: %w", file, err), nil
	}
	return merged, nil, nil
}

func ValidateWatch(w model.Watch) error {
	target, ok := strings.CutPrefix(w.Target, model.WatchTargetApp)
	if !ok {
		target, ok = strings.CutPrefix(w.Target, model.WatchTargetProject)
	}
	limit := map[string]float64{model.WatchRAMBytes: 1 << 50, model.WatchCPUPct: 100, model.WatchDown: 0, model.WatchRequests24h: 1e9, model.WatchErrorPct: 100}
	most, known := limit[w.Metric]
	switch {
	case !plain(w.ID, 64) || !ok || !plain(target, 256):
		return fmt.Errorf("config: watch %q needs a plain id and an app: or project: target", w.ID)
	case !known:
		return fmt.Errorf("config: watch %s has an unknown metric %q", w.ID, w.Metric)
	case w.Metric == model.WatchDown && (w.Op != "" || w.Value != 0):
		return fmt.Errorf("config: watch %s: down takes no op or value", w.ID)
	case w.Metric != model.WatchDown && (w.Op != model.WatchAbove && w.Op != model.WatchBelow || w.Value < 0 || w.Value > most):
		return fmt.Errorf("config: watch %s needs op above or below and a value between 0 and %g", w.ID, most)
	case w.For < 0 || w.For > 24*time.Hour || w.For%time.Minute != 0:
		return fmt.Errorf("config: watch %s: for must be whole minutes between 0 and 24h", w.ID)
	case w.Severity != model.SeverityInfo && w.Severity != model.SeverityWarning && w.Severity != model.SeverityCritical:
		return fmt.Errorf("config: watch %s has an unknown severity", w.ID)
	}
	return nil
}
