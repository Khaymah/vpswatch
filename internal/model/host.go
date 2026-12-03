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
	At                time.Time    `json:"at"`
	CPU               CPUBreakdown `json:"cpu"`
	MaxActivePct      float64      `json:"max_active_pct"`
	MemUsedBytes      uint64       `json:"mem_used_bytes"`
	SwapUsedBytes     uint64       `json:"swap_used_bytes"`
	Load1             float64      `json:"load1"`
	CPUPressurePct    float64      `json:"cpu_pressure_pct"`
	MemoryPressurePct float64      `json:"memory_pressure_pct"`
	IOPressurePct     float64      `json:"io_pressure_pct"`
}

func PointOf(h Host) HostPoint {
	c := h.CPU
	return HostPoint{
		At:                h.At,
		CPU:               c,
		MaxActivePct:      c.BusyPct() + c.IOWaitPct + c.StealPct,
		MemUsedBytes:      sat(h.Mem.TotalBytes, h.Mem.AvailableBytes),
		SwapUsedBytes:     sat(h.Mem.SwapTotalBytes, h.Mem.SwapFreeBytes),
		Load1:             h.Load.Load1,
		CPUPressurePct:    h.Pressure.CPU.SomeAvg10Pct,
		MemoryPressurePct: h.Pressure.Memory.SomeAvg10Pct,
		IOPressurePct:     h.Pressure.IO.SomeAvg10Pct,
	}
}

func sat(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}
