package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func statusOf(ss []model.SignalStatus, sig string) model.SignalStatus {
	for _, s := range ss {
		if s.Signal == sig {
			return s
		}
	}
	return model.SignalStatus{}
}

func TestHostStatus_Levels(t *testing.T) {
	h := model.Host{
		CPUCount: 2,
		Mem:      model.MemInfo{TotalBytes: 1000, AvailableBytes: 100},
		Load:     model.LoadAvg{Load5: 5},
		Disks: []model.DiskUsage{
			{Mount: "/", UsedBytes: 50, AvailBytes: 50, InodesTotal: 100, InodesUsed: 97},
			{Mount: "/data", UsedBytes: 80, AvailBytes: 20},
		},
	}
	recent := []model.HostPoint{{MaxActivePct: 70}, {MaxActivePct: 90}, {CPU: model.CPUBreakdown{StealPct: 18}}}
	ss := HostStatus(h, recent)
	cases := map[string]model.Level{
		model.SignalCPU:     model.LevelNormal,
		model.SignalMemory:  model.LevelWarning,
		model.SignalDisk:    model.LevelCritical,
		model.SignalNetwork: model.LevelUnknown,
		model.SignalLoad:    model.LevelCritical,
		model.SignalSteal:   model.LevelWarning,
	}
	for sig, want := range cases {
		if got := statusOf(ss, sig); got.Level != want {
			t.Errorf("%s: got %s want %s (%+v)", sig, got.Level, want, got)
		}
	}
	if d := statusOf(ss, model.SignalDisk); !strings.Contains(d.Detail, "inodes") || d.Value != 80 {
		t.Errorf("disk %+v", d)
	}
}

func TestHostStatus_MemoryPressureRaisesLevel(t *testing.T) {
	h := model.Host{Mem: model.MemInfo{TotalBytes: 1000, AvailableBytes: 900}}
	h.Pressure.Memory.SomeAvg60Pct = 35
	if s := statusOf(HostStatus(h, nil), model.SignalMemory); s.Level != model.LevelCritical {
		t.Errorf("got %+v", s)
	}
}

func TestDiskFindings_Thresholds(t *testing.T) {
	now := time.Unix(1764600000, 0)
	got := DiskFindings([]model.DiskUsage{
		{Mount: "/", Device: "/dev/vda1", UsedBytes: 91, AvailBytes: 9},
		{Mount: "/data", UsedBytes: 96, AvailBytes: 4},
		{Mount: "/ok", UsedBytes: 10, AvailBytes: 90},
	}, now)
	if len(got) != 3 || got["host:/ok"] != nil {
		t.Fatalf("got %+v", got)
	}
	if f := got["host:/"]; len(f) != 1 || f[0].Rule != RuleDiskFull {
		t.Errorf("root %+v", f)
	}
	if f := got["host:/data"]; len(f) != 1 || f[0].Rule != RuleDiskCritical {
		t.Errorf("data %+v", f)
	}
	bilingual(t, map[string]model.Finding{"root": got["host:/"][0], "data": got["host:/data"][0]})
}
