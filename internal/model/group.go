package model

import "time"

type Group struct {
	Key            string    `json:"key"`
	Kind           Kind      `json:"kind"`
	KindConfidence float32   `json:"kind_confidence"`
	Unit           string    `json:"unit,omitempty"`
	CgroupPath     string    `json:"cgroup_path,omitempty"`
	Procs          []ProcKey `json:"procs"`
	Ports          []uint16  `json:"ports,omitempty"`

	CPUPct           float64      `json:"cpu_pct"`
	Mem              MemBreakdown `json:"mem"`
	ReadBytesPerSec  float64      `json:"read_bytes_per_sec"`
	WriteBytesPerSec float64      `json:"write_bytes_per_sec"`
	FDCount          int          `json:"fd_count"`
	ThreadCount      int          `json:"thread_count"`
}

type MemBreakdown struct {
	AnonBytes   uint64 `json:"anon_bytes"`
	FileBytes   uint64 `json:"file_bytes"`
	ShmemBytes  uint64 `json:"shmem_bytes"`
	KernelBytes uint64 `json:"kernel_bytes"`
	SwapBytes   uint64 `json:"swap_bytes"`
	PSSBytes    uint64 `json:"pss_bytes"`
}

type GroupPoint struct {
	At               time.Time    `json:"at"`
	CPUPct           float64      `json:"cpu_pct"`
	Mem              MemBreakdown `json:"mem"`
	ReadBytesPerSec  float64      `json:"read_bytes_per_sec"`
	WriteBytesPerSec float64      `json:"write_bytes_per_sec"`
	FDCount          int          `json:"fd_count"`
	ThreadCount      int          `json:"thread_count"`
	ProcCount        int          `json:"proc_count"`
}
