package model

type Usage uint8

const (
	UsageUnknown Usage = iota
	UsageActive
	UsageIdle
	UsageOrphan
	UsageDead
)

var usageNames = []string{"unknown", "active", "idle", "orphan", "dead"}

func (u Usage) String() string { return enumName(usageNames, u) }

func (u Usage) MarshalText() ([]byte, error) { return marshalEnum(usageNames, u) }

func (u *Usage) UnmarshalText(b []byte) error { return unmarshalEnum(usageNames, b, u) }

type ServiceReport struct {
	GroupKey    string       `json:"group_key"`
	Kind        Kind         `json:"kind"`
	Unit        string       `json:"unit,omitempty"`
	Running     bool         `json:"running"`
	Usage       Usage        `json:"usage"`
	UsageReason string       `json:"usage_reason"`
	Verdict     Verdict      `json:"verdict"`
	CPUPct      float64      `json:"cpu_pct"`
	AvgCPUPct   float64      `json:"avg_cpu_pct"`
	P95CPUPct   float64      `json:"p95_cpu_pct"`
	Mem         MemBreakdown `json:"mem"`
	Ports       []uint16     `json:"ports,omitempty"`
	ProcCount   int          `json:"proc_count"`
	Vhosts      []string     `json:"vhosts,omitempty"`
	Timers      []string     `json:"timers,omitempty"`
	NRestarts   int          `json:"n_restarts"`
	State       string       `json:"state,omitempty"`
	Findings    []Finding    `json:"findings,omitempty"`
}
