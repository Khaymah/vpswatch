package model

type Cgroup struct {
	Path     string       `json:"path"`
	CPUPct   float64      `json:"cpu_pct"`
	Mem      MemBreakdown `json:"mem"`
	PIDCount int          `json:"pid_count"`
}
