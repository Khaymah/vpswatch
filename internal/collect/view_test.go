package collect

import (
	"math"
	"testing"

	"github.com/Khaymah/vpswatch/internal/model"
)

type snapshotView struct{ model.Snapshot }

func (v snapshotView) proc(t *testing.T, pid int32) model.Proc {
	t.Helper()
	for _, p := range v.Procs {
		if p.Key.PID == pid {
			return p
		}
	}
	t.Fatalf("pid %d not in snapshot", pid)
	return model.Proc{}
}

func (v snapshotView) cgroup(path string) (model.Cgroup, bool) {
	for _, c := range v.Cgroups {
		if c.Path == path {
			return c, true
		}
	}
	return model.Cgroup{}, false
}

func near(got, want float64) bool {
	return math.Abs(got-want) < 1e-6
}
