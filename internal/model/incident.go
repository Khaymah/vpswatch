package model

import "time"

type Incident struct {
	ID         int64        `json:"id"`
	StartedAt  time.Time    `json:"started_at"`
	EndedAt    time.Time    `json:"ended_at"`
	Cause      Cause        `json:"cause"`
	PeakCPUPct float64      `json:"peak_cpu_pct"`
	AvgCPUPct  float64      `json:"avg_cpu_pct"`
	BaseCPUPct float64      `json:"base_cpu_pct"`
	AtPeak     CPUBreakdown `json:"at_peak"`
	Culprits   []Culprit    `json:"culprits"`
	NewProcs   []Proc       `json:"new_procs,omitempty"`
}

func (i Incident) IsOpen() bool { return i.EndedAt.IsZero() }

type Culprit struct {
	GroupKey string  `json:"group_key"`
	Kind     Kind    `json:"kind"`
	CPUPct   float64 `json:"cpu_pct"`
	SharePct float64 `json:"share_pct"`
}

type Recurrence struct {
	Kind     string    `json:"kind"`
	EveryMin int       `json:"every_min,omitempty"`
	Hour     int       `json:"hour"`
	Minute   int       `json:"minute"`
	Count    int       `json:"count"`
	Days     int       `json:"days,omitempty"`
	Count24h int       `json:"count_24h"`
	LastAt   time.Time `json:"last_at"`
	Text     Text      `json:"text"`
}

const (
	RecurInterval = "interval"
	RecurHourly   = "hourly"
	RecurDaily    = "daily"
)

type SiteImpact struct {
	AppID          string `json:"app_id"`
	App            string `json:"app"`
	Errors5xx      int    `json:"errors_5xx"`
	UsualErrors5xx int    `json:"usual_errors_5xx"`
}
