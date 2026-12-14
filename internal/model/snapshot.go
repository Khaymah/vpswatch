package model

import "time"

type Snapshot struct {
	At          time.Time     `json:"at"`
	Interval    time.Duration `json:"interval_ns"`
	Host        Host          `json:"host"`
	Cgroups     []Cgroup      `json:"cgroups,omitempty"`
	Groups      []Group       `json:"groups"`
	Procs       []Proc        `json:"procs,omitempty"`
	NewProcs    []ProcKey     `json:"new_procs,omitempty"`
	ExitedProcs []ProcKey     `json:"exited_procs,omitempty"`
}
