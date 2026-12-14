package collect

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestCollectFirstTick(t *testing.T) {
	f := newFixture(t)
	s := f.collect(true, 0)

	if s.Interval != 0 || s.Host.CPU != (model.CPUBreakdown{}) || len(s.NewProcs) != 0 || len(s.ExitedProcs) != 0 {
		t.Fatalf("first tick must carry no deltas: %+v", s.Snapshot)
	}
	h := s.Host
	if h.CPUCount != 2 || !h.BootTime.Equal(fixtureBoot) || h.Mem.TotalBytes != 2048000*1024 || h.Mem.SwapFreeBytes != 900000*1024 {
		t.Fatalf("host: %+v", h)
	}
	if h.Load.Load1 != 0.5 || h.Pressure.CPU.SomeAvg10Pct != 1.5 || h.Pressure.IO.FullTotalUsec != 15000 {
		t.Fatalf("load/pressure: %+v %+v", h.Load, h.Pressure)
	}
	if len(s.Procs) != 4 {
		t.Fatalf("want 4 procs, got %d", len(s.Procs))
	}

	nginx := s.proc(t, 100)
	want := model.Proc{
		Key: model.ProcKey{PID: 100, StartTime: 5000}, PPID: 1, UID: 33, Comm: "nginx", Exe: "/usr/sbin/nginx",
		CgroupPath: "/system.slice/nginx.service", State: "S", StartedAt: fixtureBoot.Add(50 * time.Second),
		PSSBytes: 6000 * 1024, SwapBytes: 128 * 1024, FDCount: 4, ThreadCount: 2,
	}
	if nginx.Key != want.Key || nginx.PPID != want.PPID || nginx.UID != want.UID || nginx.Exe != want.Exe ||
		nginx.CgroupPath != want.CgroupPath || !nginx.StartedAt.Equal(want.StartedAt) || nginx.PSSBytes != want.PSSBytes ||
		nginx.SwapBytes != want.SwapBytes || nginx.FDCount != want.FDCount || nginx.ThreadCount != want.ThreadCount {
		t.Fatalf("nginx:\n got %+v\nwant %+v", nginx, want)
	}
	if !slices.Equal(nginx.ListenPorts, []uint16{80, 443}) || len(nginx.Cmdline) != 4 || nginx.RSSBytes == 0 {
		t.Fatalf("nginx ports/cmdline/rss: %v %v %d", nginx.ListenPorts, nginx.Cmdline, nginx.RSSBytes)
	}
	if node := s.proc(t, 200); !slices.Equal(node.ListenPorts, []uint16{3000}) {
		t.Fatalf("node ports: %v", node.ListenPorts)
	}
	if k := s.proc(t, 2); !k.IsKernelThread || k.Exe != "" || k.CgroupPath != "" {
		t.Fatalf("kthread: %+v", k)
	}
	if p := s.proc(t, 1); p.IsKernelThread {
		t.Fatal("systemd flagged as kernel thread")
	}
}

func TestCollectFirstTickCgroups(t *testing.T) {
	s := newFixture(t).collect(true, 0)
	var paths []string
	for _, c := range s.Cgroups {
		paths = append(paths, c.Path)
	}
	if !slices.Equal(paths, []string{"/init.scope", "/system.slice/app.service", "/system.slice/nginx.service"}) {
		t.Fatalf("cgroups: %v", paths)
	}
	app, _ := s.cgroup("/system.slice/app.service")
	if app.Mem.AnonBytes != 200000000 || app.Mem.KernelBytes != 8000000 || app.PIDCount != 11 || app.CPUPct != 0 {
		t.Fatalf("app: %+v", app)
	}
	ng, _ := s.cgroup("/system.slice/nginx.service")
	if ng.Mem.SwapBytes != 131072 || ng.Mem.ShmemBytes != 1000000 || ng.Mem.KernelBytes != 2000000 {
		t.Fatalf("nginx: %+v", ng)
	}
}

func TestCollectRates(t *testing.T) {
	f := newFixture(t)
	f.collect(true, 0)
	f.replace("proc/stat", "cpu  1000 50 500 8000 200 10 20 30", "cpu  1300 50 300 8100 220 10 20 50")
	f.replace("proc/200/stat", " 4000 1000 ", " 4150 1050 ")
	f.replace("proc/200/io", "read_bytes: 200000", "read_bytes: 202000")
	f.replace("cgroup/system.slice/app.service/cpu.stat", "usage_usec 60000000", "usage_usec 62000000")
	s := f.collect(false, 2*time.Second)

	if s.Interval != 2*time.Second {
		t.Fatalf("interval %v", s.Interval)
	}
	if !near(s.Host.CPU.UserPct, 300.0/440*100) || !near(s.Host.CPU.StealPct, 20.0/440*100) || s.Host.CPU.SystemPct != 0 {
		t.Fatalf("host cpu: %+v", s.Host.CPU)
	}
	node := s.proc(t, 200)
	if !near(node.CPUPct, 50) || !near(node.ReadBytesPerSec, 1000) || node.WriteBytesPerSec != 0 {
		t.Fatalf("node rates: cpu %v read %v write %v", node.CPUPct, node.ReadBytesPerSec, node.WriteBytesPerSec)
	}
	if app, _ := s.cgroup("/system.slice/app.service"); !near(app.CPUPct, 50) {
		t.Fatalf("app cgroup cpu %v", app.CPUPct)
	}
	if !slices.Equal(node.ListenPorts, []uint16{3000}) {
		t.Fatalf("fast tick lost cached ports: %v", node.ListenPorts)
	}
}

func TestCollectNewAndExited(t *testing.T) {
	f := newFixture(t)
	f.collect(true, 0)
	f.remove("proc/100")
	f.write("proc/300/stat", "300 (burn) R 200 300 300 0 -1 4194560 0 0 0 0 40 10 0 0 20 0 1 0 10150 0 100"+zeros(28)+"\n")
	f.write("proc/300/cgroup", "0::/system.slice/app.service\n")
	f.write("proc/300/cmdline", "burn\x00--hard\x00")
	f.replace("cgroup/system.slice/nginx.service/cpu.stat", "usage_usec 2000000", "usage_usec 2400000")
	f.replace("cgroup/system.slice/nginx.service/pids.current", "2", "0")
	s := f.collect(false, 2*time.Second)

	if !slices.Equal(s.NewProcs, []model.ProcKey{{PID: 300, StartTime: 10150}}) {
		t.Fatalf("new: %v", s.NewProcs)
	}
	if !slices.Equal(s.ExitedProcs, []model.ProcKey{{PID: 100, StartTime: 5000}}) {
		t.Fatalf("exited: %v", s.ExitedProcs)
	}
	burn := s.proc(t, 300)
	if !near(burn.CPUPct, 12.5) || burn.CgroupPath != "/system.slice/app.service" || len(burn.Cmdline) != 2 {
		t.Fatalf("burn: %+v", burn)
	}
	ng, ok := s.cgroup("/system.slice/nginx.service")
	if !ok || !near(ng.CPUPct, 10) {
		t.Fatalf("exited unit must report its last cpu: %+v %v", ng, ok)
	}
	if _, ok := f.collect(false, 2*time.Second).cgroup("/system.slice/nginx.service"); ok {
		t.Fatal("idle empty cgroup must be dropped")
	}
}

func TestCollectWithoutPressure(t *testing.T) {
	f := newFixture(t)
	f.remove("proc/pressure")
	if s := f.collect(false, 0); s.Host.Pressure != (model.PressureSet{}) {
		t.Fatalf("pressure: %+v", s.Host.Pressure)
	}
}

func TestCollectMissingStatFails(t *testing.T) {
	f := newFixture(t)
	f.remove("proc/stat")
	if _, err := f.c.Collect(false); err == nil {
		t.Fatal("want error without /proc/stat")
	}
}

func TestRunStopsOnCancel(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	got := 0
	err := f.c.Run(ctx, Ticks{Fast: time.Millisecond, Slow: 2 * time.Millisecond}, func(_ model.Snapshot, err error) {
		if err != nil {
			t.Error(err)
		}
		got++
		if got == 3 {
			cancel()
		}
	})
	if err != nil || got != 3 {
		t.Fatalf("emits: %d, err %v", got, err)
	}
}

func zeros(n int) string {
	b := make([]byte, 0, 2*n)
	for range n {
		b = append(b, " 0"...)
	}
	return string(b)
}

func TestRunRejectsZeroFastTick(t *testing.T) {
	f := newFixture(t)
	if err := f.c.Run(context.Background(), Ticks{}, func(model.Snapshot, error) {}); !errors.Is(err, ErrBadTicks) {
		t.Fatalf("got %v", err)
	}
}

func TestRunRefreshesPortsOnSlowTicksOnly(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	var ports [][]uint16
	err := f.c.Run(ctx, Ticks{Fast: time.Millisecond, Slow: 3 * time.Millisecond}, func(s model.Snapshot, err error) {
		if err != nil {
			t.Error(err)
		}
		ports = append(ports, snapshotView{s}.proc(t, 200).ListenPorts)
		if len(ports) == 1 {
			f.remove("proc/200/fd/3")
		}
		if len(ports) == 4 {
			cancel()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"[3000]", "[3000]", "[3000]", "[]"}
	for i, p := range ports {
		if got := fmt.Sprint(p); got != want[i] {
			t.Fatalf("tick %d ports %s, want %s", i, got, want[i])
		}
	}
}

func TestCollectBadCgroupIsPartial(t *testing.T) {
	f := newFixture(t)
	f.collect(true, 0)
	f.write("cgroup/system.slice/nginx.service/cpu.stat", "usage_usec broken\n")
	f.replace("proc/200/stat", " 4000 1000 ", " 4150 1050 ")
	f.clock = f.clock.Add(2 * time.Second)
	s, err := f.c.Collect(false)
	var pe *PartialError
	if !errors.As(err, &pe) || len(pe.Errs) != 1 {
		t.Fatalf("want one partial error, got %v", err)
	}
	if _, ok := (snapshotView{s}).cgroup("/system.slice/nginx.service"); ok {
		t.Fatal("broken cgroup must be skipped")
	}
	if node := (snapshotView{s}).proc(t, 200); !near(node.CPUPct, 50) {
		t.Fatalf("procs must survive a cgroup error: %v", node.CPUPct)
	}
	f.write("cgroup/system.slice/nginx.service/cpu.stat", "usage_usec 2000000\n")
	f.replace("proc/200/stat", " 4150 1050 ", " 4250 1100 ")
	if node := f.collect(false, 3*time.Second).proc(t, 200); !near(node.CPUPct, 25) {
		t.Fatalf("rate after partial tick: %v", node.CPUPct)
	}
}

func TestCollectPIDReuse(t *testing.T) {
	f := newFixture(t)
	f.collect(true, 0)
	f.replace("proc/100/stat", " 5000 ", " 10100 ")
	s := f.collect(false, 2*time.Second)
	if !slices.Equal(s.ExitedProcs, []model.ProcKey{{PID: 100, StartTime: 5000}}) ||
		!slices.Equal(s.NewProcs, []model.ProcKey{{PID: 100, StartTime: 10100}}) {
		t.Fatalf("new %v exited %v", s.NewProcs, s.ExitedProcs)
	}
	if ng := s.proc(t, 100); !near(ng.CPUPct, 37.5) {
		t.Fatalf("reused pid must count from zero: %v", ng.CPUPct)
	}
}

func TestCollectStateStaysBounded(t *testing.T) {
	f := newFixture(t)
	f.collect(true, 0)
	for i := range 50 {
		start := 10100 + i*100
		f.write("proc/300/stat", fmt.Sprintf("300 (job) R 1 300 300 0 -1 4194560 0 0 0 0 1 1 0 0 20 0 1 0 %d 0 10%s\n", start, zeros(28)))
		f.write("proc/300/cgroup", fmt.Sprintf("0::/system.slice/job-%d.service\n", i))
		f.write(fmt.Sprintf("cgroup/system.slice/job-%d.service/cpu.stat", i), "usage_usec 1\n")
		f.collect(false, time.Second)
	}
	f.remove("proc/300")
	f.collect(false, time.Second)
	f.collect(false, time.Second)
	if len(f.c.procs) != 4 || len(f.c.cgroups) != 3 {
		t.Fatalf("state grew: %d procs, %d cgroups", len(f.c.procs), len(f.c.cgroups))
	}
}

func TestCollectSkipsUnparsableProc(t *testing.T) {
	f := newFixture(t)
	f.write("proc/400/stat", "garbage\n")
	f.clock = f.clock.Add(time.Second)
	s, err := f.c.Collect(false)
	var pe *PartialError
	if !errors.As(err, &pe) || len(s.Procs) != 4 {
		t.Fatalf("err %v, procs %d", err, len(s.Procs))
	}
}
