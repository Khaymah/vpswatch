package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const DefaultPath = "/etc/vpswatch/config.yaml"

func Path() string {
	if p := os.Getenv("VPSWATCH_CONFIG"); p != "" {
		return p
	}
	return DefaultPath
}

type Config struct {
	Agent  Agent  `yaml:"agent" json:"agent"`
	Spike  Spike  `yaml:"spike" json:"spike"`
	Web    Web    `yaml:"web" json:"web"`
	Store  Store  `yaml:"store" json:"store"`
	Files  Files  `yaml:"files" json:"files"`
	Alerts Alerts `yaml:"alerts" json:"alerts"`
}

type Files struct {
	AuditEvery    time.Duration `yaml:"audit_every" json:"audit_every_ns"`
	MaxEntries    int           `yaml:"max_entries" json:"max_entries"`
	WatchPaths    []string      `yaml:"watch_paths" json:"watch_paths"`
	WatchDebounce time.Duration `yaml:"watch_debounce" json:"watch_debounce_ns"`
	MaxWatches    int           `yaml:"max_watches" json:"max_watches"`
}

type Alerts struct {
	MinSeverity string        `yaml:"min_severity" json:"min_severity"`
	Cooldown    time.Duration `yaml:"cooldown" json:"cooldown_ns"`
	MaxPerHour  int           `yaml:"max_per_hour" json:"max_per_hour"`
	Telegram    Telegram      `yaml:"telegram" json:"telegram"`
}

type Telegram struct {
	Enabled        bool   `yaml:"enabled" json:"enabled"`
	CredentialFile string `yaml:"credential_file" json:"credential_file"`
	ChatID         string `yaml:"chat_id" json:"chat_id"`
	APIURL         string `yaml:"api_url" json:"api_url"`
}

type Store struct {
	Path            string        `yaml:"path" json:"path"`
	RawRetention    time.Duration `yaml:"raw_retention" json:"raw_retention_ns"`
	MinuteRetention time.Duration `yaml:"minute_retention" json:"minute_retention_ns"`
	HourRetention   time.Duration `yaml:"hour_retention" json:"hour_retention_ns"`
}

type Agent struct {
	SocketPath     string        `yaml:"socket_path" json:"socket_path"`
	SocketGroup    string        `yaml:"socket_group" json:"socket_group"`
	ProcRoot       string        `yaml:"proc_root" json:"proc_root"`
	FastInterval   time.Duration `yaml:"fast_interval" json:"fast_interval_ns"`
	SlowInterval   time.Duration `yaml:"slow_interval" json:"slow_interval_ns"`
	SignaturesPath string        `yaml:"signatures_path" json:"signatures_path"`
	HistoryPoints  int           `yaml:"history_points" json:"history_points"`
	MaxIncidents   int           `yaml:"max_incidents" json:"max_incidents"`
}

type Spike struct {
	ThresholdPct  float64       `yaml:"threshold_pct" json:"threshold_pct"`
	MinPct        float64       `yaml:"min_pct" json:"min_pct"`
	DeltaPct      float64       `yaml:"delta_pct" json:"delta_pct"`
	HysteresisPct float64       `yaml:"hysteresis_pct" json:"hysteresis_pct"`
	Sustain       time.Duration `yaml:"sustain" json:"sustain_ns"`
	Recover       time.Duration `yaml:"recover" json:"recover_ns"`
}

type Web struct {
	SocketPath       string        `yaml:"socket_path" json:"socket_path"`
	LaunchSocketPath string        `yaml:"launch_socket_path" json:"launch_socket_path"`
	SocketGroup      string        `yaml:"socket_group" json:"socket_group"`
	SessionIdle      time.Duration `yaml:"session_idle" json:"session_idle_ns"`
	TokenTTL         time.Duration `yaml:"token_ttl" json:"token_ttl_ns"`
}

func Default() Config {
	return Config{
		Agent: Agent{
			SocketPath:     "/run/vpswatch/agent.sock",
			SocketGroup:    "vpswatch",
			ProcRoot:       "/",
			FastInterval:   time.Second,
			SlowInterval:   10 * time.Second,
			SignaturesPath: "/etc/vpswatch/signatures.yaml",
			HistoryPoints:  3600,
			MaxIncidents:   200,
		},
		Spike: Spike{
			ThresholdPct:  80,
			MinPct:        50,
			DeltaPct:      30,
			HysteresisPct: 10,
			Sustain:       5 * time.Second,
			Recover:       10 * time.Second,
		},
		Web: Web{
			SocketPath:       "/run/vpswatch/web.sock",
			LaunchSocketPath: "/run/vpswatch/launch.sock",
			SocketGroup:      "vpswatch",
			SessionIdle:      15 * time.Minute,
			TokenTTL:         60 * time.Second,
		},
		Store: Store{
			Path:            "/var/lib/vpswatch/vpswatch.db",
			RawRetention:    24 * time.Hour,
			MinuteRetention: 7 * 24 * time.Hour,
			HourRetention:   90 * 24 * time.Hour,
		},
		Files: Files{
			AuditEvery:    6 * time.Hour,
			MaxEntries:    200_000,
			WatchPaths:    []string{"/etc", "/var/www", "/var/spool/cron"},
			WatchDebounce: 2 * time.Second,
			MaxWatches:    4096,
		},
		Alerts: Alerts{
			MinSeverity: "warning",
			Cooldown:    30 * time.Minute,
			MaxPerHour:  20,
			Telegram:    Telegram{CredentialFile: "/etc/vpswatch/telegram.secret", APIURL: "https://api.telegram.org"},
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("config: read %s: %w", path, err)
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("config: parse %s: %w", path, err)
	}
	return cfg, cfg.Validate()
}

func (c Config) Validate() error {
	switch {
	case c.Agent.FastInterval < 100*time.Millisecond:
		return errors.New("config: agent.fast_interval must be at least 100ms")
	case c.Agent.SlowInterval < c.Agent.FastInterval:
		return errors.New("config: agent.slow_interval must be >= fast_interval")
	case c.Spike.ThresholdPct <= 0 || c.Spike.ThresholdPct > 100:
		return errors.New("config: spike.threshold_pct must be in (0, 100]")
	case c.Agent.HistoryPoints < 1 || c.Agent.MaxIncidents < 1:
		return errors.New("config: agent.history_points and max_incidents must be positive")
	case c.Web.TokenTTL <= 0 || c.Web.SessionIdle <= 0:
		return errors.New("config: web.token_ttl and session_idle must be positive")
	case c.Store.RawRetention < time.Hour || c.Store.MinuteRetention < c.Store.RawRetention || c.Store.HourRetention < c.Store.MinuteRetention:
		return errors.New("config: store retentions must grow raw <= minute <= hour, raw at least 1h")
	case c.Files.AuditEvery < 10*time.Minute || c.Files.MaxEntries < 1000:
		return errors.New("config: files.audit_every must be at least 10m and max_entries at least 1000")
	case c.Alerts.MinSeverity != "info" && c.Alerts.MinSeverity != "warning" && c.Alerts.MinSeverity != "critical":
		return errors.New("config: alerts.min_severity must be info, warning or critical")
	case c.Alerts.Telegram.Enabled && (c.Alerts.Telegram.ChatID == "" || c.Alerts.Telegram.CredentialFile == ""):
		return errors.New("config: alerts.telegram needs chat_id and credential_file when enabled")
	case c.Alerts.Telegram.Enabled && !strings.HasPrefix(c.Alerts.Telegram.APIURL, "https://"):
		return errors.New("config: alerts.telegram.api_url must use https")
	}
	return nil
}
