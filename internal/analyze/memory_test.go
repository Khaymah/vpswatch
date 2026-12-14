package analyze

import (
	"testing"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestMemoryReport_SplitsHostAndRanksGroups(t *testing.T) {
	const mb = 1 << 20
	mi := model.MemInfo{
		TotalBytes: 4000 * mb, FreeBytes: 500 * mb, AvailableBytes: 2000 * mb,
		BuffersBytes: 100 * mb, CachedBytes: 1500 * mb, ShmemBytes: 64 * mb,
		SlabReclaimableBytes: 128 * mb, SlabUnreclaimableBytes: 64 * mb,
		SwapTotalBytes: 1024 * mb, SwapFreeBytes: 896 * mb,
	}
	groups := []model.Group{
		{Key: "nginx.service", Mem: model.MemBreakdown{AnonBytes: 100 * mb}},
		{Key: "api.service", Mem: model.MemBreakdown{AnonBytes: 600 * mb, KernelBytes: 10 * mb}},
		{Key: "kernel", Kind: model.KindKernel},
		{Key: "idle.service"},
	}
	r := MemoryReport(t0, mi, groups)
	if r.PageCacheBytes != 1536*mb || r.SlabBytes != 192*mb || r.SwapUsedBytes != 128*mb {
		t.Errorf("host split %+v", r)
	}
	if sum := r.AppsBytes + r.PageCacheBytes + r.ShmemBytes + r.SlabBytes + r.FreeBytes; sum != r.TotalBytes {
		t.Errorf("parts sum %d != total %d", sum, r.TotalBytes)
	}
	if len(r.Groups) != 2 || r.Groups[0].GroupKey != "api.service" {
		t.Fatalf("groups %+v", r.Groups)
	}
	if r.UnattributedBytes != r.AppsBytes-700*mb {
		t.Errorf("unattributed %d", r.UnattributedBytes)
	}
}
