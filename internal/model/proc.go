package model

import (
	"strconv"
	"time"
)

type ProcKey struct {
	PID       int32  `json:"pid"`
	StartTime uint64 `json:"start_time"`
}

func (k ProcKey) String() string {
	return strconv.FormatInt(int64(k.PID), 10) + "@" + strconv.FormatUint(k.StartTime, 10)
}

type Proc struct {
	Key            ProcKey   `json:"key"`
	PPID           int32     `json:"ppid"`
	UID            uint32    `json:"uid"`
	Comm           string    `json:"comm"`
	Exe            string    `json:"exe,omitempty"`
	Cmdline        []string  `json:"cmdline,omitempty"`
	CgroupPath     string    `json:"cgroup_path"`
	State          string    `json:"state"`
	StartedAt      time.Time `json:"started_at"`
	IsKernelThread bool      `json:"is_kernel_thread"`

	CPUPct           float64  `json:"cpu_pct"`
	RSSBytes         uint64   `json:"rss_bytes"`
	PSSBytes         uint64   `json:"pss_bytes"`
	SwapBytes        uint64   `json:"swap_bytes"`
	ReadBytesPerSec  float64  `json:"read_bytes_per_sec"`
	WriteBytesPerSec float64  `json:"write_bytes_per_sec"`
	FDCount          int      `json:"fd_count"`
	ThreadCount      int      `json:"thread_count"`
	ListenPorts      []uint16 `json:"listen_ports,omitempty"`
}
