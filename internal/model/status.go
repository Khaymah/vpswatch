package model

type Level uint8

const (
	LevelUnknown Level = iota
	LevelNormal
	LevelWarning
	LevelCritical
)

var levelNames = []string{"unknown", "normal", "warning", "critical"}

func (l Level) String() string { return enumName(levelNames, l) }

func (l Level) MarshalText() ([]byte, error) { return marshalEnum(levelNames, l) }

func (l *Level) UnmarshalText(b []byte) error { return unmarshalEnum(levelNames, b, l) }

type SignalStatus struct {
	Signal string  `json:"signal"`
	Level  Level   `json:"level"`
	Value  float64 `json:"value"`
	Unit   string  `json:"unit"`
	Detail string  `json:"detail"`
}

const (
	SignalCPU     = "cpu"
	SignalMemory  = "memory"
	SignalDisk    = "disk"
	SignalNetwork = "network"
	SignalLoad    = "load"
	SignalSteal   = "steal"
)
