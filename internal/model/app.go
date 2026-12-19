package model

import "time"

type Text struct {
	AR string `json:"ar"`
	EN string `json:"en"`
}

type AppState uint8

const (
	AppUnknown AppState = iota
	AppRunning
	AppStopped
	AppFailed
	AppBroken
)

var appStateNames = []string{"unknown", "running", "stopped", "failed", "broken"}

func (s AppState) String() string { return enumName(appStateNames, s) }

func (s AppState) MarshalText() ([]byte, error) { return marshalEnum(appStateNames, s) }

func (s *AppState) UnmarshalText(b []byte) error { return unmarshalEnum(appStateNames, b, s) }

const (
	AppKindPM2     = "pm2"
	AppKindSystemd = "systemd"
	AppKindSite    = "site"
	AppKindProcess = "process"

	ReasonOK           = "ok"
	ReasonPM2Stopped   = "pm2_stopped"
	ReasonPM2NoDaemon  = "pm2_daemon_down"
	ReasonUnitFailed   = "unit_failed"
	ReasonUpstreamDown = "upstream_down"
	ReasonUnitDisabled = "unit_disabled"
	ReasonUnitNotStart = "unit_not_started"
	ReasonUnitStopped  = "unit_stopped"
)

type AppDomain struct {
	Name            string    `json:"name"`
	File            string    `json:"file"`
	UpstreamPorts   []uint16  `json:"upstream_ports,omitempty"`
	LinkedBy        string    `json:"linked_by"`
	LastRequestAt   time.Time `json:"last_request_at"`
	Requests24h     int       `json:"requests_24h"`
	BotRequests24h  int       `json:"bot_requests_24h"`
	Errors5xx24h    int       `json:"errors_5xx_24h"`
	TopPaths        []PathHit `json:"top_paths,omitempty"`
	SlowPaths       []PathHit `json:"slow_paths,omitempty"`
	TimedRequests   int       `json:"timed_requests,omitempty"`
	P50Millis       int       `json:"p50_millis,omitempty"`
	P95Millis       int       `json:"p95_millis,omitempty"`
	HasTraffic      bool      `json:"has_traffic"`
	UpstreamMissing []uint16  `json:"upstream_missing,omitempty"`
}

type PathHit struct {
	Path      string `json:"path"`
	Requests  int    `json:"requests"`
	Errors5xx int    `json:"errors_5xx"`
	Timed     int    `json:"timed,omitempty"`
	AvgMillis int    `json:"avg_millis,omitempty"`
	MaxMillis int    `json:"max_millis,omitempty"`
	P95Millis int    `json:"p95_millis,omitempty"`
}

type App struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`
	Runtime     Kind         `json:"runtime,omitempty"`
	Owner       string       `json:"owner,omitempty"`
	State       AppState     `json:"state"`
	StateReason string       `json:"state_reason"`
	StateDetail Text         `json:"state_detail"`
	StateSince  time.Time    `json:"state_since"`
	SinceExact  bool         `json:"since_exact"`
	FirstSeen   time.Time    `json:"first_seen"`
	GroupKeys   []string     `json:"group_keys,omitempty"`
	Ports       []uint16     `json:"ports,omitempty"`
	Domains     []AppDomain  `json:"domains,omitempty"`
	Dir         string       `json:"dir,omitempty"`
	Cron        []CronEntry  `json:"cron,omitempty"`
	ProcCount   int          `json:"proc_count"`
	CPUPct      float64      `json:"cpu_pct"`
	AvgCPUPct   float64      `json:"avg_cpu_pct"`
	Mem         MemBreakdown `json:"mem"`
	MemSharePct float64      `json:"mem_share_pct"`
	Restarts    int          `json:"restarts"`

	LastRequestAt time.Time `json:"last_request_at"`
	LastActiveAt  time.Time `json:"last_active_at"`
	LastOutputAt  time.Time `json:"last_output_at"`
	LastUsedAt    time.Time `json:"last_used_at"`
	Unused        bool      `json:"unused"`
	System        bool      `json:"system"`
}

type InsightItem struct {
	Subject string    `json:"subject"`
	AppID   string    `json:"app_id,omitempty"`
	Detail  Text      `json:"detail"`
	Since   time.Time `json:"since"`
	Bytes   uint64    `json:"bytes,omitempty"`
}

type Insight struct {
	ID             string        `json:"id"`
	Kind           string        `json:"kind"`
	Severity       string        `json:"severity"`
	Title          Text          `json:"title"`
	Why            Text          `json:"why"`
	Action         Text          `json:"action"`
	Commands       []string      `json:"commands,omitempty"`
	Items          []InsightItem `json:"items,omitempty"`
	Technical      []string      `json:"technical,omitempty"`
	SavesRAMBytes  uint64        `json:"saves_ram_bytes,omitempty"`
	SavesDiskBytes uint64        `json:"saves_disk_bytes,omitempty"`
	Since          time.Time     `json:"since"`
	Confidence     float64       `json:"confidence"`
	Impact         float64       `json:"impact"`
}

type Capacity struct {
	Mount           string  `json:"mount"`
	UsedPct         float64 `json:"used_pct"`
	GrowthPctPerDay float64 `json:"growth_pct_per_day"`
	DaysUntilFull   float64 `json:"days_until_full"`
	HasForecast     bool    `json:"has_forecast"`
	MemUsedPct      float64 `json:"mem_used_pct"`
	MemPeakPct      float64 `json:"mem_peak_pct"`
}

type Overview struct {
	At        time.Time `json:"at"`
	Level     Level     `json:"level"`
	Summary   Text      `json:"summary"`
	Insights  []Insight `json:"insights"`
	Capacity  Capacity  `json:"capacity"`
	AppCounts AppCounts `json:"app_counts"`
	Cleanup   Cleanup   `json:"cleanup"`
	Warming   bool      `json:"warming,omitempty"`
}

type AppCounts struct {
	Running int `json:"running"`
	Stopped int `json:"stopped"`
	Broken  int `json:"broken"`
	Unused  int `json:"unused"`
}

type Cleanup struct {
	RAMBytes  uint64 `json:"ram_bytes"`
	DiskBytes uint64 `json:"disk_bytes"`
	Count     int    `json:"count"`
}

type Traffic struct {
	LastRequestAt  time.Time `json:"last_request_at"`
	LastHumanAt    time.Time `json:"last_human_at"`
	Requests24h    int       `json:"requests_24h"`
	BotRequests24h int       `json:"bot_requests_24h"`
	Errors5xx24h   int       `json:"errors_5xx_24h"`
	TopPaths       []PathHit `json:"top_paths,omitempty"`
	SlowPaths      []PathHit `json:"slow_paths,omitempty"`
	TimedRequests  int       `json:"timed_requests,omitempty"`
	P50Millis      int       `json:"p50_millis,omitempty"`
	P95Millis      int       `json:"p95_millis,omitempty"`
}

type AppRecord struct {
	ID            string
	FirstSeen     time.Time
	State         AppState
	StateSince    time.Time
	SinceExact    bool
	LastRequestAt time.Time
	LastActiveAt  time.Time
}

type ChannelStatus struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	LastOKAt    time.Time `json:"last_ok_at"`
	LastErrorAt time.Time `json:"last_error_at"`
	LastError   string    `json:"last_error,omitempty"`
}

func (c ChannelStatus) Failing() bool {
	return !c.LastErrorAt.IsZero() && c.LastErrorAt.After(c.LastOKAt)
}

type AppProc struct {
	PID       int32     `json:"pid"`
	PPID      int32     `json:"ppid"`
	Depth     int       `json:"depth"`
	Name      string    `json:"name"`
	CPUPct    float64   `json:"cpu_pct"`
	RSSBytes  uint64    `json:"rss_bytes"`
	Threads   int       `json:"threads"`
	FDs       int       `json:"fds"`
	Sockets   int       `json:"sockets"`
	Files     int       `json:"files"`
	Pipes     int       `json:"pipes"`
	FDKinds   bool      `json:"fd_kinds"`
	StartedAt time.Time `json:"started_at"`
}

type HourTraffic struct {
	At        time.Time `json:"at"`
	Requests  int       `json:"requests"`
	Bots      int       `json:"bots"`
	Errors5xx int       `json:"errors_5xx"`
}

type MemoryTrend struct {
	GrowthBytesPerDay float64 `json:"growth_bytes_per_day"`
	R2                float64 `json:"r2"`
	Growing           bool    `json:"growing"`
	DaysUntilPressure float64 `json:"days_until_pressure"`
	Text              Text    `json:"text"`
}

type AppDisk struct {
	TotalBytes    uint64      `json:"total_bytes"`
	GrowthBytes7d int64       `json:"growth_bytes_7d"`
	HasGrowth     bool        `json:"has_growth"`
	Paths         []PathUsage `json:"paths"`
	Waste         []Waste     `json:"waste"`
}

type Trigger struct {
	Kind     string   `json:"kind"`
	Text     Text     `json:"text"`
	Evidence []string `json:"evidence"`
}

const (
	TriggerTraffic = "traffic"
	TriggerCron    = "cron"
	TriggerChange  = "change"
	TriggerUnknown = "unknown"

	PatternSteady  = "steady"
	PatternPeak    = "peak_hour"
	PatternQuiet   = "quiet"
	PatternMixed   = "mixed"
	PatternUnknown = "unknown"
)

type AppAnalysis struct {
	AppID          string          `json:"app_id"`
	At             time.Time       `json:"at"`
	Processes      []AppProc       `json:"processes"`
	Heatmap        [7][24]float64  `json:"heatmap"`
	HeatmapSamples [7][24]int      `json:"heatmap_samples"`
	Pattern        string          `json:"pattern"`
	PatternText    Text            `json:"pattern_text"`
	PeakHour       int             `json:"peak_hour"`
	Memory         MemoryTrend     `json:"memory"`
	Disk           AppDisk         `json:"disk"`
	Traffic        []HourTraffic   `json:"traffic"`
	ErrorBursts    []HourTraffic   `json:"error_bursts"`
	Timeline       []Event         `json:"timeline"`
	LogErrors      []LogErrorGroup `json:"log_errors"`
	ErrorHours     []HourCount     `json:"error_hours"`
	PHPSlow        PHPSlow         `json:"php_slow"`
}

type PHPSlowFunc struct {
	Function string `json:"function"`
	Count    int    `json:"count"`
}

type PHPSlow struct {
	Known    bool          `json:"known"`
	Count24h int           `json:"count_24h"`
	LastAt   time.Time     `json:"last_at"`
	Top      []PHPSlowFunc `json:"top"`
}

type HourCount struct {
	At    time.Time `json:"at"`
	Count int       `json:"count"`
}

type LogErrorGroup struct {
	Source  string    `json:"source"`
	Message string    `json:"message"`
	Count   int       `json:"count"`
	LastAt  time.Time `json:"last_at"`
}

type TLSCheck struct {
	NotAfter time.Time `json:"not_after"`
	DaysLeft int       `json:"days_left"`
	Issuer   string    `json:"issuer,omitempty"`
	Problem  string    `json:"problem,omitempty"`
}

type SiteCheck struct {
	Domain     string    `json:"domain"`
	URL        string    `json:"url"`
	At         time.Time `json:"at"`
	OK         bool      `json:"ok"`
	Status     int       `json:"status"`
	Millis     int       `json:"millis"`
	Error      string    `json:"error,omitempty"`
	FailingFor int       `json:"failing_for"`
	Since      time.Time `json:"since"`
	TLS        *TLSCheck `json:"tls,omitempty"`
}

type ExposedPort struct {
	Port    uint16 `json:"port"`
	Address string `json:"address"`
	AppID   string `json:"app_id,omitempty"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
}

type FirewallState struct {
	Known  bool   `json:"known"`
	Active bool   `json:"active"`
	Name   string `json:"name,omitempty"`
}

type LoginSource struct {
	Address string `json:"address"`
	Count   int    `json:"count"`
}

type SSHState struct {
	ConfigKnown      bool          `json:"config_known"`
	PasswordLogin    bool          `json:"password_login"`
	RootLogin        string        `json:"root_login"`
	LogKnown         bool          `json:"log_known"`
	Failed24h        int           `json:"failed_24h"`
	TopSources       []LoginSource `json:"top_sources"`
	NewLogins        []LoginSource `json:"new_logins"`
	Accepted24h      int           `json:"accepted_24h"`
	AcceptedPassword int           `json:"accepted_password_24h"`
}

type UpdateState struct {
	Known          bool      `json:"known"`
	Manager        string    `json:"manager,omitempty"`
	Pending        int       `json:"pending"`
	Security       int       `json:"security"`
	SecurityKnown  bool      `json:"security_known"`
	RebootRequired bool      `json:"reboot_required"`
	KernelNewer    bool      `json:"kernel_newer"`
	OS             string    `json:"os"`
	EOL            time.Time `json:"eol"`
	EOLKnown       bool      `json:"eol_known"`
}

type BackupTarget struct {
	Kind      string    `json:"kind"`
	Name      string    `json:"name"`
	LastAt    time.Time `json:"last_at"`
	LastBytes uint64    `json:"last_bytes"`
	PrevBytes uint64    `json:"prev_bytes"`
	Count     int       `json:"count"`
	File      string    `json:"file,omitempty"`
}

type BackupState struct {
	Dirs    []string       `json:"dirs"`
	Files   int            `json:"files"`
	Targets []BackupTarget `json:"targets"`
	Tools   []string       `json:"tools"`
}

type HygieneFinding struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	Site string `json:"site,omitempty"`
}

const (
	HygieneEnvReadable = "env_world_readable"
	HygieneGitInRoot   = "git_in_web_root"
	HygieneArchive     = "archive_in_web_root"
)

type Posture struct {
	At          time.Time        `json:"at"`
	SitesAt     time.Time        `json:"sites_at"`
	SitesOn     bool             `json:"sites_on"`
	Sites       []SiteCheck      `json:"sites"`
	Exposed     []ExposedPort    `json:"exposed"`
	Firewall    FirewallState    `json:"firewall"`
	SSH         SSHState         `json:"ssh"`
	Updates     UpdateState      `json:"updates"`
	Backups     BackupState      `json:"backups"`
	Hygiene     []HygieneFinding `json:"hygiene"`
	CertRenews  bool             `json:"cert_renewal_found"`
	CertRenewer string           `json:"-"`
	Journal     JournalState     `json:"journal"`
}

type ShareRow struct {
	ID              string  `json:"id"`
	Name            string  `json:"name"`
	Project         string  `json:"project"`
	Apps            int     `json:"apps"`
	AvgCPUPct       float64 `json:"avg_cpu_pct"`
	CPUSharePct     float64 `json:"cpu_share_pct"`
	AvgMemBytes     uint64  `json:"avg_mem_bytes"`
	MemSharePct     float64 `json:"mem_share_pct"`
	DiskBytes       uint64  `json:"disk_bytes"`
	DiskSharePct    float64 `json:"disk_share_pct"`
	Requests        int     `json:"requests"`
	TrafficSharePct float64 `json:"traffic_share_pct"`
	SharePct        float64 `json:"share_pct"`
}

type Report struct {
	From       time.Time  `json:"from"`
	To         time.Time  `json:"to"`
	Days       int        `json:"days"`
	Host       string     `json:"host"`
	HasHistory bool       `json:"has_history"`
	Apps       []ShareRow `json:"apps"`
	Projects   []ShareRow `json:"projects"`
	Summary    Text       `json:"summary"`
	Happened   []Text     `json:"happened"`
	Fixed      []Text     `json:"fixed"`
	Next       []Text     `json:"next"`
}
