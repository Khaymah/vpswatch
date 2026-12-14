package classify

import (
	"slices"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	keyKernel      = "kernel"
	deletedSuffix  = " (deleted)"
	userSlice      = "/user.slice"
	userSlicePrefx = userSlice + "/"
)

var containerScopes = []string{"docker-", "libpod-", "cri-containerd-", "crio-"}

type bucket struct {
	key        string
	unit       string
	cgroupPath string
	inUser     bool
	procs      []*model.Proc
	ports      []uint16
}

func bucketProcs(procs []model.Proc) []*bucket {
	byKey := map[string]*bucket{}
	var order []*bucket
	for i := range procs {
		p := &procs[i]
		key, unit, path := groupKey(p)
		b, ok := byKey[key]
		if !ok {
			b = &bucket{key: key, unit: unit, cgroupPath: path}
			byKey[key] = b
			order = append(order, b)
		}
		b.inUser = b.inUser || isUserSlice(p.CgroupPath)
		b.procs = append(b.procs, p)
		for _, port := range p.ListenPorts {
			if !slices.Contains(b.ports, port) {
				b.ports = append(b.ports, port)
			}
		}
	}
	slices.SortFunc(order, func(a, b *bucket) int { return strings.Compare(a.key, b.key) })
	for _, b := range order {
		slices.Sort(b.ports)
	}
	return order
}

func groupKey(p *model.Proc) (key, unit, unitPath string) {
	if p.IsKernelThread {
		return keyKernel, "", ""
	}
	if u, path, manager := unitOf(p.CgroupPath); u != "" {
		if manager != "" {
			return manager + "/" + u, u, path
		}
		return u, u, path
	}
	if exe := cleanExe(p.Exe); exe != "" {
		return "exe:" + exe, "", ""
	}
	return "comm:" + p.Comm, "", ""
}

func unitOf(cgroupPath string) (unit, unitPath, manager string) {
	parts := strings.Split(cgroupPath, "/")
	for i := len(parts) - 1; i >= 0; i-- {
		if isUnit(parts[i]) {
			return parts[i], strings.Join(parts[:i+1], "/"), userManager(parts[:i])
		}
	}
	return "", "", ""
}

func isUnit(part string) bool {
	if strings.HasSuffix(part, ".service") {
		return true
	}
	if !strings.HasSuffix(part, ".scope") {
		return false
	}
	return slices.ContainsFunc(containerScopes, func(p string) bool { return strings.HasPrefix(part, p) })
}

func userManager(parents []string) string {
	for _, p := range parents {
		if strings.HasPrefix(p, "user@") && strings.HasSuffix(p, ".service") {
			return p
		}
	}
	return ""
}

func isUserSlice(path string) bool {
	return path == userSlice || strings.HasPrefix(path, userSlicePrefx)
}

func cleanExe(exe string) string {
	return strings.TrimSuffix(exe, deletedSuffix)
}

func aggregate(b *bucket, cgroups []model.Cgroup) model.Group {
	g := model.Group{Key: b.key, Unit: b.unit, CgroupPath: b.cgroupPath, Ports: slices.Clone(b.ports), Procs: make([]model.ProcKey, 0, len(b.procs))}
	for _, p := range b.procs {
		g.Procs = append(g.Procs, p.Key)
		g.CPUPct += p.CPUPct
		g.Mem.PSSBytes += p.PSSBytes
		g.Mem.SwapBytes += p.SwapBytes
		g.ReadBytesPerSec += p.ReadBytesPerSec
		g.WriteBytesPerSec += p.WriteBytesPerSec
		g.FDCount += p.FDCount
		g.ThreadCount += p.ThreadCount
	}
	if cg, ok := unitCgroup(g.CgroupPath, cgroups); ok {
		pss := g.Mem.PSSBytes
		g.CPUPct, g.Mem = cg.CPUPct, cg.Mem
		g.Mem.PSSBytes = pss
	}
	return g
}

func unitCgroup(unitPath string, cgroups []model.Cgroup) (model.Cgroup, bool) {
	if unitPath == "" {
		return model.Cgroup{}, false
	}
	var tops []model.Cgroup
	for _, cg := range cgroups {
		if cg.Path == unitPath {
			return cg, true
		}
		if strings.HasPrefix(cg.Path, unitPath+"/") && !hasListedAncestor(cg.Path, unitPath, cgroups) {
			tops = append(tops, cg)
		}
	}
	if len(tops) == 0 {
		return model.Cgroup{}, false
	}
	var sum model.Cgroup
	for _, cg := range tops {
		sum.CPUPct += cg.CPUPct
		sum.PIDCount += cg.PIDCount
		sum.Mem.AnonBytes += cg.Mem.AnonBytes
		sum.Mem.FileBytes += cg.Mem.FileBytes
		sum.Mem.ShmemBytes += cg.Mem.ShmemBytes
		sum.Mem.KernelBytes += cg.Mem.KernelBytes
		sum.Mem.SwapBytes += cg.Mem.SwapBytes
	}
	return sum, true
}

func hasListedAncestor(path, unitPath string, cgroups []model.Cgroup) bool {
	for _, cg := range cgroups {
		if cg.Path != path && strings.HasPrefix(path, cg.Path+"/") && strings.HasPrefix(cg.Path, unitPath+"/") {
			return true
		}
	}
	return false
}
