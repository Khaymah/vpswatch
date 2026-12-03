package collect

import (
	"fmt"

	"github.com/Khaymah/vpswatch/internal/model"
)

func ReadMemInfo(src Source) (model.MemInfo, error) {
	b, err := src.ReadFile("proc/meminfo")
	if err != nil {
		return model.MemInfo{}, fmt.Errorf("collect: read proc/meminfo: %w", err)
	}
	kv := keyValues(b, ":")
	return model.MemInfo{
		TotalBytes:             parseKB(kv["MemTotal"]),
		AvailableBytes:         parseKB(kv["MemAvailable"]),
		FreeBytes:              parseKB(kv["MemFree"]),
		BuffersBytes:           parseKB(kv["Buffers"]),
		CachedBytes:            parseKB(kv["Cached"]),
		ShmemBytes:             parseKB(kv["Shmem"]),
		SlabReclaimableBytes:   parseKB(kv["SReclaimable"]),
		SlabUnreclaimableBytes: parseKB(kv["SUnreclaim"]),
		SwapTotalBytes:         parseKB(kv["SwapTotal"]),
		SwapFreeBytes:          parseKB(kv["SwapFree"]),
	}, nil
}
