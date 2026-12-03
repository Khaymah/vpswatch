package model

import "time"

type Snapshot struct {
	At          time.Time     `json:"at"`
	Interval    time.Duration `json:"interval_ns"`
	Host        Host          `json:"host"`
	Groups      []Group       `json:"groups"`
	Procs       []Proc        `json:"procs,omitempty"`
	NewProcs    []ProcKey     `json:"new_procs,omitempty"`
	ExitedProcs []ProcKey     `json:"exited_procs,omitempty"`
	Cgroups     []Cgroup      `json:"-"`
}

type Cgroup struct {
	Path   string       `json:"path"`
	CPUPct float64      `json:"cpu_pct"`
	Mem    MemBreakdown `json:"mem"`
}
