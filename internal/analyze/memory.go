package analyze

import (
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func MemoryReport(at time.Time, mi model.MemInfo, groups []model.Group) model.MemReport {
	slab := mi.SlabReclaimableBytes + mi.SlabUnreclaimableBytes
	cache := sat(mi.BuffersBytes+mi.CachedBytes, mi.ShmemBytes)
	r := model.MemReport{
		At:             at,
		TotalBytes:     mi.TotalBytes,
		AvailableBytes: mi.AvailableBytes,
		PageCacheBytes: cache,
		ShmemBytes:     mi.ShmemBytes,
		SlabBytes:      slab,
		FreeBytes:      mi.FreeBytes,
		AppsBytes:      sat(mi.TotalBytes, mi.FreeBytes+cache+mi.ShmemBytes+slab),
		SwapTotalBytes: mi.SwapTotalBytes,
		SwapUsedBytes:  sat(mi.SwapTotalBytes, mi.SwapFreeBytes),
	}
	var attributed uint64
	for _, g := range groups {
		if g.Kind == model.KindKernel {
			continue
		}
		owned := g.Mem.AnonBytes + g.Mem.KernelBytes
		if owned == 0 {
			continue
		}
		attributed += g.Mem.AnonBytes
		share := 0.0
		if mi.TotalBytes > 0 {
			share = float64(owned) / float64(mi.TotalBytes) * 100
		}
		r.Groups = append(r.Groups, model.GroupMem{GroupKey: g.Key, Kind: g.Kind, Mem: g.Mem, SharePct: share})
	}
	sort.Slice(r.Groups, func(i, j int) bool {
		if r.Groups[i].Mem.AnonBytes != r.Groups[j].Mem.AnonBytes {
			return r.Groups[i].Mem.AnonBytes > r.Groups[j].Mem.AnonBytes
		}
		return r.Groups[i].GroupKey < r.Groups[j].GroupKey
	})
	r.UnattributedBytes = sat(r.AppsBytes, attributed)
	return r
}

func sat(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}
