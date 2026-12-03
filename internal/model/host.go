package model

import "time"

type Host struct {
	At       time.Time    `json:"at"`
	BootTime time.Time    `json:"boot_time"`
	CPUCount int          `json:"cpu_count"`
	CPU      CPUBreakdown `json:"cpu"`
	Mem      MemInfo      `json:"mem"`
	Load     LoadAvg      `json:"load"`
	Pressure PressureSet  `json:"pressure"`
	Disks    []DiskUsage  `json:"disks"`
	Net      NetIO        `json:"net"`
	DiskIO   DiskIO       `json:"disk_io"`
}

type DiskUsage struct {
	Mount       string `json:"mount"`
	Device      string `json:"device"`
	FSType      string `json:"fs_type"`
	TotalBytes  uint64 `json:"total_bytes"`
	UsedBytes   uint64 `json:"used_bytes"`
	AvailBytes  uint64 `json:"avail_bytes"`
	InodesTotal uint64 `json:"inodes_total"`
	InodesUsed  uint64 `json:"inodes_used"`
}

func (d DiskUsage) UsedPct() float64 {
	if d.UsedBytes+d.AvailBytes == 0 {
		return 0
	}
	return float64(d.UsedBytes) / float64(d.UsedBytes+d.AvailBytes) * 100
}

func (d DiskUsage) InodesUsedPct() float64 {
	if d.InodesTotal == 0 {
		return 0
	}
	return float64(d.InodesUsed) / float64(d.InodesTotal) * 100
}

type NetIO struct {
	RxBytesPerSec float64 `json:"rx_bytes_per_sec"`
	TxBytesPerSec float64 `json:"tx_bytes_per_sec"`
}

type DiskIO struct {
	ReadBytesPerSec  float64 `json:"read_bytes_per_sec"`
	WriteBytesPerSec float64 `json:"write_bytes_per_sec"`
}

func FullestDisk(disks []DiskUsage) (DiskUsage, bool) {
	var best DiskUsage
	found := false
	for _, d := range disks {
		if !found || d.UsedPct() > best.UsedPct() {
			best, found = d, true
		}
	}
	return best, found
}

type CPUBreakdown struct {
	UserPct    float64 `json:"user_pct"`
	NicePct    float64 `json:"nice_pct"`
	SystemPct  float64 `json:"system_pct"`
	IRQPct     float64 `json:"irq_pct"`
	SoftIRQPct float64 `json:"softirq_pct"`
	IOWaitPct  float64 `json:"iowait_pct"`
	StealPct   float64 `json:"steal_pct"`
	IdlePct    float64 `json:"idle_pct"`
}

func (c CPUBreakdown) BusyPct() float64 {
	return c.UserPct + c.NicePct + c.SystemPct + c.IRQPct + c.SoftIRQPct
}

type MemInfo struct {
	TotalBytes             uint64 `json:"total_bytes"`
	AvailableBytes         uint64 `json:"available_bytes"`
	FreeBytes              uint64 `json:"free_bytes"`
	BuffersBytes           uint64 `json:"buffers_bytes"`
	CachedBytes            uint64 `json:"cached_bytes"`
	ShmemBytes             uint64 `json:"shmem_bytes"`
	SlabReclaimableBytes   uint64 `json:"slab_reclaimable_bytes"`
	SlabUnreclaimableBytes uint64 `json:"slab_unreclaimable_bytes"`
	SwapTotalBytes         uint64 `json:"swap_total_bytes"`
	SwapFreeBytes          uint64 `json:"swap_free_bytes"`
}

type LoadAvg struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}

type PressureSet struct {
	CPU    Pressure `json:"cpu"`
	Memory Pressure `json:"memory"`
	IO     Pressure `json:"io"`
}

type Pressure struct {
	SomeAvg10Pct  float64 `json:"some_avg10_pct"`
	SomeAvg60Pct  float64 `json:"some_avg60_pct"`
	SomeAvg300Pct float64 `json:"some_avg300_pct"`
	SomeTotalUsec uint64  `json:"some_total_usec"`
	FullAvg10Pct  float64 `json:"full_avg10_pct"`
	FullAvg60Pct  float64 `json:"full_avg60_pct"`
	FullAvg300Pct float64 `json:"full_avg300_pct"`
	FullTotalUsec uint64  `json:"full_total_usec"`
}

type HostPoint struct {
	At                   time.Time    `json:"at"`
	CPU                  CPUBreakdown `json:"cpu"`
	MaxActivePct         float64      `json:"max_active_pct"`
	MemUsedBytes         uint64       `json:"mem_used_bytes"`
	SwapUsedBytes        uint64       `json:"swap_used_bytes"`
	Load1                float64      `json:"load1"`
	CPUPressurePct       float64      `json:"cpu_pressure_pct"`
	MemoryPressurePct    float64      `json:"memory_pressure_pct"`
	IOPressurePct        float64      `json:"io_pressure_pct"`
	DiskUsedPct          float64      `json:"disk_used_pct"`
	NetRxBytesPerSec     float64      `json:"net_rx_bytes_per_sec"`
	NetTxBytesPerSec     float64      `json:"net_tx_bytes_per_sec"`
	DiskReadBytesPerSec  float64      `json:"disk_read_bytes_per_sec"`
	DiskWriteBytesPerSec float64      `json:"disk_write_bytes_per_sec"`
}

func PointOf(h Host) HostPoint {
	c := h.CPU
	return HostPoint{
		At:                   h.At,
		CPU:                  c,
		MaxActivePct:         c.BusyPct() + c.IOWaitPct + c.StealPct,
		MemUsedBytes:         sat(h.Mem.TotalBytes, h.Mem.AvailableBytes),
		SwapUsedBytes:        sat(h.Mem.SwapTotalBytes, h.Mem.SwapFreeBytes),
		Load1:                h.Load.Load1,
		CPUPressurePct:       h.Pressure.CPU.SomeAvg10Pct,
		MemoryPressurePct:    h.Pressure.Memory.SomeAvg10Pct,
		IOPressurePct:        h.Pressure.IO.SomeAvg10Pct,
		DiskUsedPct:          fullestPct(h.Disks),
		NetRxBytesPerSec:     h.Net.RxBytesPerSec,
		NetTxBytesPerSec:     h.Net.TxBytesPerSec,
		DiskReadBytesPerSec:  h.DiskIO.ReadBytesPerSec,
		DiskWriteBytesPerSec: h.DiskIO.WriteBytesPerSec,
	}
}

func fullestPct(disks []DiskUsage) float64 {
	d, ok := FullestDisk(disks)
	if !ok {
		return 0
	}
	return d.UsedPct()
}

func sat(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}
