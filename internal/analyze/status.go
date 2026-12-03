package analyze

import (
	"fmt"

	"github.com/Khaymah/vpswatch/internal/model"
)

type threshold struct{ warn, crit float64 }

var (
	cpuLevels    = threshold{80, 95}
	memLevels    = threshold{85, 95}
	diskLevels   = threshold{85, 95}
	loadLevels   = threshold{1, 2}
	stealLevels  = threshold{5, 15}
	memPSILevels = threshold{10, 30}
)

func (t threshold) level(v float64) model.Level {
	switch {
	case v >= t.crit:
		return model.LevelCritical
	case v >= t.warn:
		return model.LevelWarning
	}
	return model.LevelNormal
}

func HostStatus(h model.Host, recent []model.HostPoint) []model.SignalStatus {
	var active, steal float64
	for _, p := range recent {
		active += p.MaxActivePct
		steal += p.CPU.StealPct
	}
	if n := float64(len(recent)); n > 0 {
		active, steal = active/n, steal/n
	} else {
		active, steal = ActivePct(h.CPU), h.CPU.StealPct
	}
	out := []model.SignalStatus{
		{Signal: model.SignalCPU, Level: cpuLevels.level(active), Value: active, Unit: "%", Detail: fmt.Sprintf("busy + iowait + steal, %d-sample average", max(len(recent), 1))},
		memoryStatus(h),
		diskStatus(h.Disks),
		{Signal: model.SignalNetwork, Level: model.LevelUnknown, Value: h.Net.RxBytesPerSec + h.Net.TxBytesPerSec, Unit: "B/s", Detail: "throughput only; link capacity is not known"},
		loadStatus(h),
		{Signal: model.SignalSteal, Level: stealLevels.level(steal), Value: steal, Unit: "%", Detail: "CPU time taken by the hypervisor"},
	}
	return out
}

func memoryStatus(h model.Host) model.SignalStatus {
	s := model.SignalStatus{Signal: model.SignalMemory, Unit: "%"}
	if h.Mem.TotalBytes == 0 {
		s.Level, s.Detail = model.LevelUnknown, "no meminfo"
		return s
	}
	used := float64(h.Mem.TotalBytes-min(h.Mem.AvailableBytes, h.Mem.TotalBytes)) / float64(h.Mem.TotalBytes) * 100
	s.Value, s.Level = used, memLevels.level(used)
	s.Detail = "used = total - available"
	if psi := h.Pressure.Memory.SomeAvg60Pct; memPSILevels.level(psi) > s.Level {
		s.Level = memPSILevels.level(psi)
		s.Detail = fmt.Sprintf("memory pressure %.1f%% of the last minute", psi)
	}
	return s
}

func diskStatus(disks []model.DiskUsage) model.SignalStatus {
	s := model.SignalStatus{Signal: model.SignalDisk, Unit: "%"}
	d, ok := model.FullestDisk(disks)
	if !ok {
		s.Level, s.Detail = model.LevelUnknown, "no disks reported yet"
		return s
	}
	s.Value, s.Level = d.UsedPct(), diskLevels.level(d.UsedPct())
	s.Detail = "fullest mount " + d.Mount
	var worstInodes model.DiskUsage
	for _, x := range disks {
		if x.InodesUsedPct() > worstInodes.InodesUsedPct() {
			worstInodes = x
		}
	}
	if l := diskLevels.level(worstInodes.InodesUsedPct()); l > s.Level {
		s.Level = l
		s.Detail = fmt.Sprintf("inodes %.0f%% used on %s", worstInodes.InodesUsedPct(), worstInodes.Mount)
	}
	return s
}

func loadStatus(h model.Host) model.SignalStatus {
	per := h.Load.Load5 / float64(max(h.CPUCount, 1))
	return model.SignalStatus{Signal: model.SignalLoad, Level: loadLevels.level(per), Value: h.Load.Load5, Unit: "", Detail: fmt.Sprintf("5-minute load on %d cores (%.2f per core)", h.CPUCount, per)}
}
