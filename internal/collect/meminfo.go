package collect

import (
	"fmt"

	"github.com/prometheus/procfs"

	"github.com/Khaymah/vpswatch/internal/model"
)

func (s Source) readMemInfo() (model.MemInfo, error) {
	m, err := s.proc.Meminfo()
	if err != nil {
		return model.MemInfo{}, fmt.Errorf("collect: read meminfo: %w", err)
	}
	return memInfo(m), nil
}

func memInfo(m procfs.Meminfo) model.MemInfo {
	return model.MemInfo{
		TotalBytes:             deref(m.MemTotalBytes),
		AvailableBytes:         deref(m.MemAvailableBytes),
		FreeBytes:              deref(m.MemFreeBytes),
		BuffersBytes:           deref(m.BuffersBytes),
		CachedBytes:            deref(m.CachedBytes),
		ShmemBytes:             deref(m.ShmemBytes),
		SlabReclaimableBytes:   deref(m.SReclaimableBytes),
		SlabUnreclaimableBytes: deref(m.SUnreclaimBytes),
		SwapTotalBytes:         deref(m.SwapTotalBytes),
		SwapFreeBytes:          deref(m.SwapFreeBytes),
	}
}

func deref(p *uint64) uint64 {
	if p == nil {
		return 0
	}
	return *p
}
