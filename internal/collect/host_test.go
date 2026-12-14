package collect

import (
	"math"
	"testing"
	"time"
)

var fixture = NewDirSource("testdata/root")

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestReadHostStat_ParsesTotalsAndCPUCount(t *testing.T) {
	hs, err := ReadHostStat(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if hs.CPUCount != 2 || hs.CPU.User != 10000 || hs.CPU.Steal != 300 {
		t.Errorf("got %+v", hs)
	}
	if !hs.BootTime.Equal(time.Unix(1764500000, 0)) {
		t.Errorf("boot time %v", hs.BootTime)
	}
}

func TestCPUBreakdownBetween_SplitsIOWaitAndSteal(t *testing.T) {
	prev := CPUTimes{User: 100, Idle: 100}
	cur := CPUTimes{User: 150, Idle: 120, IOWait: 20, Steal: 10}
	b := CPUBreakdownBetween(prev, cur)
	if !near(b.UserPct, 50) || !near(b.IOWaitPct, 20) || !near(b.StealPct, 10) || !near(b.IdlePct, 20) {
		t.Errorf("got %+v", b)
	}
	if !near(b.BusyPct(), 50) {
		t.Errorf("busy %v", b.BusyPct())
	}
}

func TestCPUBreakdownBetween_CounterResetGivesZero(t *testing.T) {
	b := CPUBreakdownBetween(CPUTimes{User: 100}, CPUTimes{User: 100})
	if b.BusyPct() != 0 {
		t.Errorf("got %+v", b)
	}
}

func TestReadMemInfo_ConvertsKB(t *testing.T) {
	m, err := ReadMemInfo(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if m.TotalBytes != 4029440*1024 || m.SwapFreeBytes != 917504*1024 || m.SlabUnreclaimableBytes != 65536*1024 {
		t.Errorf("got %+v", m)
	}
}

func TestReadLoadAvg(t *testing.T) {
	l, err := ReadLoadAvg(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if l.Load1 != 0.52 || l.Load15 != 0.40 {
		t.Errorf("got %+v", l)
	}
}

func TestReadPressure_SomeAndFull(t *testing.T) {
	p, err := ReadPressure(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if p.CPU.SomeAvg10Pct != 1.5 || p.IO.FullTotalUsec != 55555 || p.Memory.SomeAvg60Pct != 0.1 {
		t.Errorf("got %+v", p)
	}
}

func TestReadPressure_MissingFileErrors(t *testing.T) {
	if _, err := ReadPressure(NewDirSource(t.TempDir())); err == nil {
		t.Error("expected error")
	}
}
