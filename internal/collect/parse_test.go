package collect

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/prometheus/procfs"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestCPUBreakdown(t *testing.T) {
	base := procfs.CPUStat{User: 10, Nice: 1, System: 5, Idle: 80, Iowait: 2, IRQ: 0.5, SoftIRQ: 0.5, Steal: 1}
	tests := []struct {
		name string
		cur  procfs.CPUStat
		want model.CPUBreakdown
	}{
		{
			name: "busy user with steal and iowait",
			cur:  procfs.CPUStat{User: 70, Nice: 1, System: 15, Idle: 90, Iowait: 12, IRQ: 0.5, SoftIRQ: 0.5, Steal: 11},
			want: model.CPUBreakdown{UserPct: 60, SystemPct: 10, IdlePct: 10, IOWaitPct: 10, StealPct: 10},
		},
		{
			name: "no time passed",
			cur:  base,
			want: model.CPUBreakdown{},
		},
		{
			name: "counter went backwards",
			cur:  procfs.CPUStat{User: 5, Idle: 90},
			want: model.CPUBreakdown{IdlePct: 100},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cpuBreakdown(base, tt.cur); !breakdownNear(got, tt.want) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func breakdownNear(a, b model.CPUBreakdown) bool {
	return near(a.UserPct, b.UserPct) && near(a.NicePct, b.NicePct) && near(a.SystemPct, b.SystemPct) &&
		near(a.IRQPct, b.IRQPct) && near(a.SoftIRQPct, b.SoftIRQPct) && near(a.IOWaitPct, b.IOWaitPct) &&
		near(a.StealPct, b.StealPct) && near(a.IdlePct, b.IdlePct)
}

func TestMemBreakdown(t *testing.T) {
	tests := []struct {
		name string
		stat map[string]uint64
		want uint64
	}{
		{"kernel key", map[string]uint64{"kernel": 900, "slab": 100}, 900},
		{"older kernel sums parts", map[string]uint64{"slab": 100, "kernel_stack": 20, "pagetables": 30, "sock": 4, "percpu": 6}, 160},
		{"nothing", map[string]uint64{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := memBreakdown(tt.stat, 7); got.KernelBytes != tt.want || got.SwapBytes != 7 {
				t.Fatalf("got %+v, want kernel %d swap 7", got, tt.want)
			}
		})
	}
}

func TestSocketInode(t *testing.T) {
	tests := map[string]uint64{
		"socket:[5001]":      5001,
		"socket:[]":          0,
		"socket:[abc]":       0,
		"pipe:[5001]":        0,
		"/var/log/nginx.log": 0,
		"":                   0,
	}
	for in, want := range tests {
		if got := socketInode(in); got != want {
			t.Errorf("socketInode(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestReadFlatKeyed(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good")
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(good, []byte("usage_usec 42\nnoise\nuser_usec 7\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("usage_usec many\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readFlatKeyed(good)
	if err != nil || got["usage_usec"] != 42 || got["user_usec"] != 7 {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := readFlatKeyed(bad); err == nil {
		t.Fatal("want parse error")
	}
}

func TestReadCgroupStaysUnderRoot(t *testing.T) {
	f := newFixture(t)
	st, err := f.c.src.readCgroup("/../../system.slice/app.service")
	if err != nil || !st.OK || st.UsageUsec != 60000000 {
		t.Fatalf("got %+v, %v", st, err)
	}
}
