package model

import "time"

const (
	WatchRAMBytes    = "ram_bytes"
	WatchCPUPct      = "cpu_pct"
	WatchDown        = "down"
	WatchRequests24h = "requests_24h"
	WatchErrorPct    = "error_pct"

	WatchAbove = "above"
	WatchBelow = "below"

	WatchTargetApp     = "app:"
	WatchTargetProject = "project:"
)

var WatchMetrics = []string{WatchRAMBytes, WatchCPUPct, WatchDown, WatchRequests24h, WatchErrorPct}

type Watch struct {
	ID       string        `yaml:"id" json:"id"`
	Target   string        `yaml:"target" json:"target"`
	Metric   string        `yaml:"metric" json:"metric"`
	Op       string        `yaml:"op" json:"op"`
	Value    float64       `yaml:"value" json:"value"`
	For      time.Duration `yaml:"for" json:"for_ns"`
	Severity string        `yaml:"severity" json:"severity"`
}
