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
	HasTraffic      bool      `json:"has_traffic"`
	UpstreamMissing []uint16  `json:"upstream_missing,omitempty"`
}

type PathHit struct {
	Path      string `json:"path"`
	Requests  int    `json:"requests"`
	Errors5xx int    `json:"errors_5xx"`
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
}

type LogErrorGroup struct {
	Source  string    `json:"source"`
	Message string    `json:"message"`
	Count   int       `json:"count"`
	LastAt  time.Time `json:"last_at"`
}
