package model

import "time"

type PathOwner struct {
	Path     string `json:"path"`
	GroupKey string `json:"group_key,omitempty"`
	Source   string `json:"source"`
}

type PathUsage struct {
	Path          string    `json:"path"`
	GroupKey      string    `json:"group_key,omitempty"`
	Source        string    `json:"source"`
	Bytes         uint64    `json:"bytes"`
	Files         int       `json:"files"`
	GrowthBytes7d int64     `json:"growth_bytes_7d"`
	HasGrowth     bool      `json:"has_growth"`
	NewestModAt   time.Time `json:"newest_mod_at,omitempty"`
	LastAccessAt  time.Time `json:"last_access_at,omitempty"`
	AtimeMode     string    `json:"atime_mode"`
	Truncated     bool      `json:"truncated"`
	Top           []SubDir  `json:"top,omitempty"`
}

type SubDir struct {
	Name  string `json:"name"`
	Bytes uint64 `json:"bytes"`
}

type Waste struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	GroupKey string `json:"group_key,omitempty"`
	Bytes    uint64 `json:"bytes"`
	Detail   string `json:"detail"`
}

type FileAudit struct {
	At               time.Time     `json:"at"`
	Duration         time.Duration `json:"duration_ns"`
	Paths            []PathUsage   `json:"paths"`
	Waste            []Waste       `json:"waste"`
	ReclaimableBytes uint64        `json:"reclaimable_bytes"`
	Errors           []string      `json:"errors,omitempty"`
	Databases        []Database    `json:"databases"`
	SlowQueries      SlowQueries   `json:"slow_queries"`
	PGSlowQueries    SlowQueries   `json:"pg_slow_queries"`
}

type SlowDatabase struct {
	Name            string  `json:"name"`
	Count           int     `json:"count"`
	AvgSeconds      float64 `json:"avg_seconds"`
	MaxSeconds      float64 `json:"max_seconds"`
	MaxRowsExamined uint64  `json:"max_rows_examined"`
}

type SlowQueries struct {
	Known      bool           `json:"known"`
	File       string         `json:"file,omitempty"`
	Count24h   int            `json:"count_24h"`
	MaxSeconds float64        `json:"max_seconds"`
	LastAt     time.Time      `json:"last_at"`
	Databases  []SlowDatabase `json:"databases"`
}

type DBTable struct {
	Name  string `json:"name"`
	Bytes uint64 `json:"bytes"`
}

type Database struct {
	Engine        string    `json:"engine"`
	Name          string    `json:"name"`
	Path          string    `json:"path"`
	Bytes         uint64    `json:"bytes"`
	System        bool      `json:"system"`
	Tables        []DBTable `json:"tables"`
	GrowthBytes7d int64     `json:"growth_bytes_7d"`
	HasGrowth     bool      `json:"has_growth"`
}

type Event struct {
	ID       int64     `json:"id"`
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"`
	Severity string    `json:"severity"`
	GroupKey string    `json:"group_key,omitempty"`
	Path     string    `json:"path,omitempty"`
	Detail   string    `json:"detail"`
	Text     Text      `json:"text"`
}

const (
	EventFileChanged     = "file_changed"
	EventIncidentOpened  = "incident_opened"
	EventIncidentClosed  = "incident_closed"
	EventFindingOpened   = "finding_opened"
	EventFindingResolved = "finding_resolved"
	EventUnitFailed      = "unit_failed"
	EventAgentStarted    = "agent_started"
	EventAgentUpdated    = "agent_updated"
	EventSettingsChanged = "settings_changed"
	EventAppRestarted    = "app_restarted"
	EventAppDeployed     = "app_deployed"
	EventPackagesChanged = "packages_changed"
	EventActionRun       = "action_run"
)

const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

func SeverityRank(s string) int {
	switch s {
	case SeverityCritical:
		return 2
	case SeverityWarning:
		return 1
	}
	return 0
}
