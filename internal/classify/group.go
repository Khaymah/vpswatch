package classify

import (
	"path"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/Khaymah/vpswatch/internal/model"
)

const KernelGroupKey = "kernel"

type Grouper struct {
	m       *Matcher
	aliases atomic.Pointer[map[int32]string]
}

func (gr *Grouper) SetAliases(a map[int32]string) { gr.aliases.Store(&a) }

func (gr *Grouper) aliasFor(p model.Proc, byPID map[int32]model.Proc) (string, bool) {
	ap := gr.aliases.Load()
	if ap == nil || len(*ap) == 0 {
		return "", false
	}
	if k, ok := (*ap)[p.Key.PID]; ok {
		return k, true
	}
	if parent, ok := byPID[p.PPID]; ok {
		if k, ok := (*ap)[parent.Key.PID]; ok {
			return k, true
		}
	}
	return "", false
}

func New(sigs []Signature) *Grouper { return &Grouper{m: NewMatcher(sigs)} }

type groupAcc struct {
	g        model.Group
	cgroup   string
	subjects []Subject
	ports    map[uint16]struct{}
	cpuSum   float64
	rssSum   uint64
	swapSum  uint64
	pssSum   uint64
}

func (gr *Grouper) Group(procs []model.Proc, cgroups []model.Cgroup) []model.Group {
	byPath := make(map[string]model.Cgroup, len(cgroups))
	for _, c := range cgroups {
		byPath[c.Path] = c
	}
	byPID := make(map[int32]model.Proc, len(procs))
	for _, p := range procs {
		byPID[p.Key.PID] = p
	}
	accs := map[string]*groupAcc{}
	split := map[string]bool{}
	for _, p := range procs {
		key, unit, cg := KeyFor(p)
		if alias, ok := gr.aliasFor(p, byPID); ok {
			key, unit = alias, ""
			split[cg] = true
		}
		a := accs[key]
		if a == nil {
			a = &groupAcc{g: model.Group{Key: key, Unit: unit, CgroupPath: cg}, cgroup: cg, ports: map[uint16]struct{}{}}
			accs[key] = a
		}
		a.g.Procs = append(a.g.Procs, p.Key)
		a.cpuSum += p.CPUPct
		a.rssSum += p.RSSBytes
		a.swapSum += p.SwapBytes
		a.pssSum += p.PSSBytes
		a.g.ReadBytesPerSec += p.ReadBytesPerSec
		a.g.WriteBytesPerSec += p.WriteBytesPerSec
		a.g.FDCount += p.FDCount
		a.g.ThreadCount += p.ThreadCount
		for _, port := range p.Ports {
			a.ports[port] = struct{}{}
		}
		if !p.IsKernelThread {
			a.subjects = append(a.subjects, Subject{Unit: unit, Exe: cleanExe(p.Exe), Comm: p.Comm, Cmdline: strings.Join(p.Cmdline, " ")})
		}
	}
	out := make([]model.Group, 0, len(accs))
	for _, a := range accs {
		if split[a.cgroup] {
			a.g.Unit = ""
		}
		gr.finish(a, byPath, cgroups)
		if split[a.cgroup] && strings.HasSuffix(a.g.Key, ".service") {
			a.g.Unit = a.g.Key
		}
		out = append(out, a.g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPUPct != out[j].CPUPct {
			return out[i].CPUPct > out[j].CPUPct
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func (gr *Grouper) finish(a *groupAcc, byPath map[string]model.Cgroup, cgroups []model.Cgroup) {
	g := &a.g
	if cg, ok := unitStats(a.cgroup, byPath, cgroups); ok && g.Unit != "" {
		g.CPUPct = cg.CPUPct
		g.Mem = cg.Mem
	} else {
		g.CPUPct = a.cpuSum
		g.Mem = model.MemBreakdown{AnonBytes: a.rssSum, SwapBytes: a.swapSum}
	}
	g.Mem.PSSBytes = a.pssSum
	for p := range a.ports {
		g.Ports = append(g.Ports, p)
	}
	sort.Slice(g.Ports, func(i, j int) bool { return g.Ports[i] < g.Ports[j] })
	switch {
	case g.Key == KernelGroupKey:
		g.Kind, g.KindConfidence = model.KindKernel, 1
		return
	case isSessionScope(a.cgroup):
		g.Kind, g.KindConfidence = model.KindUserSession, 1
		return
	}
	for _, s := range a.subjects {
		if k, c := gr.m.Match(s); c > g.KindConfidence {
			g.Kind, g.KindConfidence = k, c
		}
	}
	if g.Kind == "" {
		g.Kind = model.KindUnknown
	}
}

func KeyFor(p model.Proc) (key, unit, cgroup string) {
	if p.IsKernelThread {
		return KernelGroupKey, "", ""
	}
	cg := p.CgroupPath
	if u, dir := unitOf(cg); u != "" && !isSessionScope(cg) {
		if m := userManager(dir, u); m != "" {
			return m + "/" + u, u, dir
		}
		return u, u, dir
	}
	if exe := cleanExe(p.Exe); exe != "" {
		return "exe:" + exe, "", cg
	}
	return "comm:" + p.Comm, "", cg
}

func unitOf(cgroupPath string) (unit, unitPath string) {
	if cgroupPath == "" || cgroupPath == "/" {
		return "", ""
	}
	for dir := cgroupPath; dir != "/" && dir != "."; dir = path.Dir(dir) {
		base := path.Base(dir)
		if strings.HasSuffix(base, ".service") || strings.HasSuffix(base, ".scope") {
			return base, dir
		}
	}
	return "", ""
}

func userManager(unitPath, unit string) string {
	for dir := path.Dir(unitPath); dir != "/" && dir != "."; dir = path.Dir(dir) {
		base := path.Base(dir)
		if strings.HasPrefix(base, "user@") && strings.HasSuffix(base, ".service") && base != unit {
			return base
		}
	}
	return ""
}

func cleanExe(exe string) string {
	return strings.TrimSuffix(exe, " (deleted)")
}

func unitStats(unitPath string, byPath map[string]model.Cgroup, cgroups []model.Cgroup) (model.Cgroup, bool) {
	if unitPath == "" {
		return model.Cgroup{}, false
	}
	if cg, ok := byPath[unitPath]; ok {
		return cg, true
	}
	var sum model.Cgroup
	found := false
	for _, cg := range cgroups {
		if !strings.HasPrefix(cg.Path, unitPath+"/") || listedAncestor(cg.Path, unitPath, byPath) {
			continue
		}
		found = true
		sum.CPUPct += cg.CPUPct
		sum.Mem.AnonBytes += cg.Mem.AnonBytes
		sum.Mem.FileBytes += cg.Mem.FileBytes
		sum.Mem.ShmemBytes += cg.Mem.ShmemBytes
		sum.Mem.KernelBytes += cg.Mem.KernelBytes
		sum.Mem.SwapBytes += cg.Mem.SwapBytes
	}
	return sum, found
}

func listedAncestor(cgPath, unitPath string, byPath map[string]model.Cgroup) bool {
	for dir := path.Dir(cgPath); dir != unitPath && strings.HasPrefix(dir, unitPath+"/"); dir = path.Dir(dir) {
		if _, ok := byPath[dir]; ok {
			return true
		}
	}
	return false
}

func isSessionScope(cgroupPath string) bool {
	return strings.HasPrefix(cgroupPath, "/user.slice/") && strings.HasPrefix(path.Base(cgroupPath), "session-")
}
