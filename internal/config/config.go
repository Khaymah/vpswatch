package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/Khaymah/vpswatch/internal/model"
)

const DefaultPath = "/etc/vpswatch/config.yaml"

func Path() string {
	if p := os.Getenv("VPSWATCH_CONFIG"); p != "" {
		return p
	}
	return DefaultPath
}

type Config struct {
	Agent     Agent         `yaml:"agent" json:"agent"`
	Spike     Spike         `yaml:"spike" json:"spike"`
	Web       Web           `yaml:"web" json:"web"`
	Store     Store         `yaml:"store" json:"store"`
	Files     Files         `yaml:"files" json:"files"`
	Inventory Inventory     `yaml:"inventory" json:"inventory"`
	Update    Update        `yaml:"update" json:"update"`
	Alerts    Alerts        `yaml:"alerts" json:"alerts"`
	Language  string        `yaml:"language" json:"language"`
	Onboarded bool          `yaml:"onboarded" json:"onboarded"`
	Insights  Insights      `yaml:"insights" json:"insights"`
	Projects  []Project     `yaml:"projects" json:"projects"`
	Watches   []model.Watch `yaml:"watches" json:"watches"`
	Checks    Checks        `yaml:"checks" json:"checks"`
	AI        AI            `yaml:"ai" json:"ai"`
}

type Update struct {
	Channel string `yaml:"channel" json:"channel"`
}

type Inventory struct {
	Panel         string   `yaml:"panel" json:"panel"`
	NginxConfDirs []string `yaml:"nginx_conf_dirs" json:"nginx_conf_dirs"`
}

type Files struct {
	ExtraRoots    []string      `yaml:"extra_roots" json:"extra_roots"`
	AuditEvery    time.Duration `yaml:"audit_every" json:"audit_every_ns"`
	MaxEntries    int           `yaml:"max_entries" json:"max_entries"`
	TotalEntries  int           `yaml:"total_entries" json:"total_entries"`
	AuditCPUPct   float64       `yaml:"audit_cpu_pct" json:"audit_cpu_pct"`
	WatchPaths    []string      `yaml:"watch_paths" json:"watch_paths"`
	WatchDebounce time.Duration `yaml:"watch_debounce" json:"watch_debounce_ns"`
	MaxWatches    int           `yaml:"max_watches" json:"max_watches"`
}

type Alerts struct {
	MinSeverity string        `yaml:"min_severity" json:"min_severity"`
	Cooldown    time.Duration `yaml:"cooldown" json:"cooldown_ns"`
	MaxPerHour  int           `yaml:"max_per_hour" json:"max_per_hour"`
	Telegram    Telegram      `yaml:"telegram" json:"telegram"`
	Channels    []Channel     `yaml:"channels" json:"channels"`
	Digest      Digest        `yaml:"digest" json:"digest"`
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
	StateDir       string        `yaml:"state_dir" json:"state_dir"`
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
	SocketPath        string        `yaml:"socket_path" json:"socket_path"`
	LaunchSocketPath  string        `yaml:"launch_socket_path" json:"launch_socket_path"`
	SocketGroup       string        `yaml:"socket_group" json:"socket_group"`
	SessionIdle       time.Duration `yaml:"session_idle" json:"session_idle_ns"`
	TokenTTL          time.Duration `yaml:"token_ttl" json:"token_ttl_ns"`
	Listen            string        `yaml:"listen" json:"listen"`
	PublicURL         string        `yaml:"public_url" json:"public_url"`
	TrustedProxies    []string      `yaml:"trusted_proxies" json:"trusted_proxies"`
	AllowPlainHTTP    bool          `yaml:"allow_plain_http" json:"allow_plain_http"`
	TLS               TLS           `yaml:"tls" json:"tls"`
	LoginTTL          time.Duration `yaml:"login_ttl" json:"login_ttl_ns"`
	RemoteSessionIdle time.Duration `yaml:"remote_session_idle" json:"remote_session_idle_ns"`
	SessionMax        time.Duration `yaml:"session_max" json:"session_max_ns"`
}

type TLS struct {
	ACMEDomain   string `yaml:"acme_domain" json:"acme_domain"`
	ACMEEmail    string `yaml:"acme_email" json:"acme_email"`
	ACMECacheDir string `yaml:"acme_cache_dir" json:"acme_cache_dir"`
	CertFile     string `yaml:"cert_file" json:"cert_file"`
	KeyFile      string `yaml:"key_file" json:"key_file"`
}

func (t TLS) Enabled() bool { return t.ACMEDomain != "" || t.CertFile != "" || t.KeyFile != "" }

func (w Web) Remote() bool { return w.Listen != "" }

func (w Web) Mode() string {
	switch {
	case !w.Remote():
		return "ssh"
	case w.TLS.Enabled():
		return "direct"
	case isLoopbackListen(w.Listen):
		return "proxy"
	}
	return "private"
}

func isLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.IsLoopback()
}

func (w Web) validate() error {
	if w.LoginTTL < 30*time.Second || w.LoginTTL > time.Hour {
		return errors.New("config: web.login_ttl must be between 30s and 1h")
	}
	if w.RemoteSessionIdle <= 0 || w.SessionMax < w.RemoteSessionIdle || w.SessionMax < w.SessionIdle {
		return errors.New("config: web.session_max must be >= session_idle and remote_session_idle, and both positive")
	}
	for _, p := range w.TrustedProxies {
		if _, err := parsePrefix(p); err != nil {
			return fmt.Errorf("config: web.trusted_proxies: %q is not an IP or CIDR", p)
		}
	}
	if !w.Remote() {
		return nil
	}
	if _, _, err := net.SplitHostPort(w.Listen); err != nil {
		return fmt.Errorf("config: web.listen %q must be host:port", w.Listen)
	}
	u, err := url.Parse(w.PublicURL)
	if w.PublicURL == "" || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
		return errors.New("config: web.public_url is required when web.listen is set, as http(s)://host[:port] with no path")
	}
	t := w.TLS
	if t.ACMEDomain != "" && (t.CertFile != "" || t.KeyFile != "") {
		return errors.New("config: web.tls: use acme_domain or cert_file/key_file, not both")
	}
	if (t.CertFile == "") != (t.KeyFile == "") {
		return errors.New("config: web.tls needs both cert_file and key_file")
	}
	if t.Enabled() && u.Scheme != "https" {
		return errors.New("config: web.public_url must be https when web.tls is set")
	}
	if t.ACMEDomain != "" {
		if _, port, _ := net.SplitHostPort(w.Listen); port != "443" {
			return errors.New("config: web.tls.acme_domain needs web.listen on port 443")
		}
		if u.Hostname() != t.ACMEDomain {
			return errors.New("config: web.public_url host must equal web.tls.acme_domain")
		}
	}
	if !t.Enabled() && !isLoopbackListen(w.Listen) {
		if !w.AllowPlainHTTP {
			return errors.New("config: refusing plain HTTP on a non-loopback address; set web.tls, listen on 127.0.0.1 behind a TLS proxy, or set web.allow_plain_http: true for a private network such as Tailscale")
		}
		if !privateListen(w.Listen) {
			return errors.New("config: web.allow_plain_http needs web.listen on a private address (100.64.0.0/10, 10/8, 172.16/12, 192.168/16 or fc00::/7), not a public or wildcard one")
		}
	}
	if !t.Enabled() && u.Scheme != "https" && !w.AllowPlainHTTP {
		return errors.New("config: web.public_url must be https unless web.allow_plain_http is set")
	}
	return nil
}

var privateRanges = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("fc00::/7"),
}

func privateListen(listen string) bool {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	for _, p := range privateRanges {
		if p.Contains(ip.Unmap()) {
			return true
		}
	}
	return false
}

func (w Web) ProxyPrefixes() []netip.Prefix {
	if ps := w.TrustedPrefixes(); len(ps) > 0 {
		return ps
	}
	if w.Mode() == "proxy" {
		return []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	}
	return nil
}

func parsePrefix(s string) (netip.Prefix, error) {
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(a, a.BitLen()), nil
}

func (w Web) TrustedPrefixes() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range w.TrustedProxies {
		if pp, err := parsePrefix(p); err == nil {
			out = append(out, pp)
		}
	}
	return out
}

func Default() Config {
	return Config{
		Agent: Agent{
			SocketPath:     "/run/vpswatch/agent.sock",
			SocketGroup:    "vpswatch",
			StateDir:       "/var/lib/vpswatch",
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
			SocketPath:        "/run/vpswatch/web.sock",
			LaunchSocketPath:  "/run/vpswatch/launch.sock",
			SocketGroup:       "vpswatch",
			SessionIdle:       15 * time.Minute,
			TokenTTL:          60 * time.Second,
			LoginTTL:          10 * time.Minute,
			RemoteSessionIdle: time.Hour,
			SessionMax:        12 * time.Hour,
			TLS:               TLS{ACMECacheDir: "/var/lib/vpswatch-web/acme"},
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
			TotalEntries:  1_000_000,
			AuditCPUPct:   10,
			WatchPaths:    []string{"/etc", "/var/www", "/var/spool/cron"},
			WatchDebounce: 2 * time.Second,
			MaxWatches:    4096,
		},
		Inventory: Inventory{Panel: "auto"},
		Update:    Update{Channel: "auto"},
		Language:  "ar",
		Checks:    Checks{Sites: true},
		AI:        AI{Model: "claude-opus-5-5", ChatScopes: DefaultChatScopes()},
		Insights:  Insights{UnusedAfterDays: 14},
		Alerts: Alerts{
			MinSeverity: "warning",
			Cooldown:    30 * time.Minute,
			MaxPerHour:  20,
			Telegram:    Telegram{CredentialFile: "/etc/vpswatch/telegram.secret", APIURL: "https://api.telegram.org"},
			Digest:      Digest{Weekday: 0, Hour: 9},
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
	case c.Files.AuditEvery < 10*time.Minute || c.Files.MaxEntries < 1000 || c.Files.TotalEntries < c.Files.MaxEntries:
		return errors.New("config: files.audit_every must be at least 10m, max_entries at least 1000 and total_entries at least max_entries")
	case c.Files.AuditCPUPct <= 0 || c.Files.AuditCPUPct > 100:
		return errors.New("config: files.audit_cpu_pct must be in (0, 100]")
	case c.Update.Channel != "auto" && c.Update.Channel != "stable" && c.Update.Channel != "rc" && c.Update.Channel != "off":
		return errors.New("config: update.channel must be auto, stable, rc or off")
	case c.Inventory.Panel != "auto" && c.Inventory.Panel != "none" && c.Inventory.Panel != "aapanel":
		return errors.New("config: inventory.panel must be auto, none or aapanel")
	case c.Alerts.MinSeverity != "info" && c.Alerts.MinSeverity != "warning" && c.Alerts.MinSeverity != "critical":
		return errors.New("config: alerts.min_severity must be info, warning or critical")
	case c.Alerts.Telegram.Enabled && (c.Alerts.Telegram.ChatID == "" || c.Alerts.Telegram.CredentialFile == ""):
		return errors.New("config: alerts.telegram needs chat_id and credential_file when enabled")
	case c.Alerts.Telegram.Enabled && !strings.HasPrefix(c.Alerts.Telegram.APIURL, "https://"):
		return errors.New("config: alerts.telegram.api_url must use https")
	}
	if err := c.validateSettings(); err != nil {
		return err
	}
	return c.Web.validate()
}
