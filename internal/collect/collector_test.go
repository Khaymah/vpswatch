package collect

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(target, out)
		case d.IsDir():
			return os.MkdirAll(out, 0o755)
		default:
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(out, b, 0o644)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func rewrite(t *testing.T, path, old, repl string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, old) {
		t.Fatalf("%s does not contain %q", path, old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(s, old, repl, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func findProc(procs []model.Proc, pid int32) *model.Proc {
	for i := range procs {
		if procs[i].Key.PID == pid {
			return &procs[i]
		}
	}
	return nil
}

func TestCollector_Collect_RatesOnSecondTick(t *testing.T) {
	root := copyTree(t, "testdata/root")
	c := New(NewDirSource(root), Options{CmdlineFilter: func(s []string) []string { return append([]string{"filtered"}, s[1:]...) }})
	t0 := time.Unix(1764600000, 0)
	first, err := c.Collect(t0)
	if err != nil {
		t.Fatal(err)
	}
	if first.Host.CPU.BusyPct() != 0 || len(first.NewProcs) != 0 {
		t.Errorf("first tick should have no rates: %+v", first.Host.CPU)
	}
	node := findProc(first.Procs, 900)
	if node == nil || node.Cmdline[0] != "filtered" || node.PSSBytes != 75000*1024 || len(node.Ports) != 1 || node.Ports[0] != 3000 {
		t.Fatalf("node proc %+v", node)
	}
	if nginx := findProc(first.Procs, 812); nginx == nil || len(nginx.Ports) != 1 || nginx.Ports[0] != 80 {
		t.Errorf("nginx ports %+v", nginx)
	}

	rewrite(t, filepath.Join(root, "proc/stat"), "cpu  10000 500 3000 80000 1200 100 200 300", "cpu  10100 500 3000 80050 1250 100 200 300")
	rewrite(t, filepath.Join(root, "proc/900/stat"), " 3000 700 ", " 3100 700 ")
	rewrite(t, filepath.Join(root, "proc/900/io"), "read_bytes: 4096", "read_bytes: 8192")
	rewrite(t, filepath.Join(root, "sys/fs/cgroup/system.slice/api.service/cpu.stat"), "usage_usec 5000000", "usage_usec 6000000")
	if err := os.RemoveAll(filepath.Join(root, "proc/813")); err != nil {
		t.Fatal(err)
	}

	second, err := c.Collect(t0.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if !near(second.Host.CPU.UserPct, 50) || !near(second.Host.CPU.IOWaitPct, 25) {
		t.Errorf("host cpu %+v", second.Host.CPU)
	}
	node = findProc(second.Procs, 900)
	if !near(node.CPUPct, 50) || node.ReadBytesPerSec != 0 {
		t.Errorf("node rates cpu=%v read=%v", node.CPUPct, node.ReadBytesPerSec)
	}
	if len(second.ExitedProcs) != 1 || second.ExitedProcs[0].PID != 813 {
		t.Errorf("exited %+v", second.ExitedProcs)
	}
	if second.Interval != time.Second {
		t.Errorf("interval %v", second.Interval)
	}
	var api *model.Cgroup
	for i := range second.Cgroups {
		if second.Cgroups[i].Path == "/system.slice/api.service" {
			api = &second.Cgroups[i]
		}
	}
	if api == nil || !near(api.CPUPct, 50) || api.Mem.AnonBytes != 150994944 {
		t.Errorf("api cgroup %+v", api)
	}

	third, err := c.Collect(t0.Add(10 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if node = findProc(third.Procs, 900); !near(node.ReadBytesPerSec, 409.6) {
		t.Errorf("io rate on the slow tick = %v, want 409.6", node.ReadBytesPerSec)
	}
}

func TestCollector_Collect_DetectsNewProc(t *testing.T) {
	root := copyTree(t, "testdata/root")
	c := New(NewDirSource(root), Options{})
	t0 := time.Unix(1764600000, 0)
	if _, err := c.Collect(t0); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "proc/950"), 0o755); err != nil {
		t.Fatal(err)
	}
	stat := "950 (burn) R 1 950 950 0 -1 4194560 0 0 0 0 50 0 0 0 20 0 1 0 7000 0 0"
	if err := os.WriteFile(filepath.Join(root, "proc/950/stat"), []byte(stat), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := c.Collect(t0.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.NewProcs) != 1 || snap.NewProcs[0] != (model.ProcKey{PID: 950, StartTime: 7000}) {
		t.Errorf("new procs %+v", snap.NewProcs)
	}
	burn := findProc(snap.Procs, 950)
	if burn == nil || !burn.StartedAt.Equal(time.Unix(1764500000+70, 0)) {
		t.Errorf("burn %+v", burn)
	}
}

func cgroupMem(snap model.Snapshot, path string) uint64 {
	for _, cg := range snap.Cgroups {
		if cg.Path == path {
			return cg.Mem.AnonBytes
		}
	}
	return 0
}

func TestCollector_Collect_PSSAndPortsOnDeepCadence(t *testing.T) {
	root := copyTree(t, "testdata/root")
	c := New(NewDirSource(root), Options{})
	t0 := time.Unix(1764600000, 0)
	if _, err := c.Collect(t0); err != nil {
		t.Fatal(err)
	}
	rewrite(t, filepath.Join(root, "proc/900/smaps_rollup"), "75000 kB", "80000 kB")
	rewrite(t, filepath.Join(root, "proc/net/tcp"), ":0BB8", ":0BB9")
	rewrite(t, filepath.Join(root, "sys/fs/cgroup/system.slice/api.service/memory.stat"), "anon 150994944", "anon 160000000")
	snap, err := c.Collect(t0.Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if got := cgroupMem(snap, "/system.slice/api.service"); got != 150994944 {
		t.Errorf("cgroup memory re-read on a fast tick: %d", got)
	}
	snap, err = c.Collect(t0.Add(10 * time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if got := cgroupMem(snap, "/system.slice/api.service"); got != 160000000 {
		t.Errorf("cgroup memory on a slow tick = %d, want 160000000", got)
	}
	node := findProc(snap.Procs, 900)
	if node.PSSBytes != 75000*1024 {
		t.Errorf("pss re-read before DeepEvery: %d", node.PSSBytes)
	}
	if len(node.Ports) != 1 || node.Ports[0] != 3000 {
		t.Errorf("ports re-read before DeepEvery: %v", node.Ports)
	}
	snap, err = c.Collect(t0.Add(5 * time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	node = findProc(snap.Procs, 900)
	if node.PSSBytes != 80000*1024 {
		t.Errorf("pss after DeepEvery = %d, want %d", node.PSSBytes, 80000*1024)
	}
	if len(node.Ports) != 1 || node.Ports[0] != 3001 {
		t.Errorf("ports after DeepEvery = %v, want [3001]", node.Ports)
	}
}
