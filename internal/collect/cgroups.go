package collect

import (
	"slices"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type cgroupPrev struct {
	UsageUsec uint64
	At        time.Time
}

func (c *Loop) collectCgroups(t tick, procs []model.Proc, partial *[]error) []model.Cgroup {
	live, paths := cgroupPaths(procs, c.cgroups)
	next := make(map[string]cgroupPrev, len(paths))
	out := make([]model.Cgroup, 0, len(paths))
	for _, path := range paths {
		st, err := c.src.readCgroup(path)
		if err != nil {
			*partial = append(*partial, err)
			continue
		}
		if !st.OK {
			continue
		}
		cg := model.Cgroup{Path: path, Mem: st.Mem, PIDCount: st.PIDCount}
		cg.CPUPct = cgroupCPUPct(c.cgroups[path], st.UsageUsec, t)
		if !live[path] && cg.PIDCount == 0 && cg.CPUPct == 0 {
			continue
		}
		next[path] = cgroupPrev{UsageUsec: st.UsageUsec, At: t.at}
		out = append(out, cg)
	}
	c.cgroups = next
	return out
}

func cgroupPaths(procs []model.Proc, prev map[string]cgroupPrev) (map[string]bool, []string) {
	live := map[string]bool{}
	for _, p := range procs {
		if p.CgroupPath != "" && p.CgroupPath != "/" {
			live[p.CgroupPath] = true
		}
	}
	paths := make([]string, 0, len(live)+len(prev))
	for p := range live {
		paths = append(paths, p)
	}
	for p := range prev {
		if !live[p] {
			paths = append(paths, p)
		}
	}
	slices.Sort(paths)
	return live, paths
}

func cgroupCPUPct(prev cgroupPrev, usageUsec uint64, t tick) float64 {
	if prev.At.IsZero() {
		return 0
	}
	secs := t.at.Sub(prev.At).Seconds()
	return perSec(float64(prev.UsageUsec), float64(usageUsec), secs) / 1e6 / float64(t.cpuCount) * 100
}
