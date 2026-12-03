package classify

import (
	"path"
	"sort"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

const KernelGroupKey = "kernel"

type Grouper struct {
	m *Matcher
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
	accs := map[string]*groupAcc{}
	for _, p := range procs {
		key, unit, cg := KeyFor(p)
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
			a.subjects = append(a.subjects, Subject{Unit: unit, Exe: p.Exe, Comm: p.Comm, Cmdline: strings.Join(p.Cmdline, " ")})
		}
	}
	out := make([]model.Group, 0, len(accs))
	for _, a := range accs {
		gr.finish(a, byPath)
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

func (gr *Grouper) finish(a *groupAcc, byPath map[string]model.Cgroup) {
	g := &a.g
	if cg, ok := byPath[a.cgroup]; ok && a.cgroup != "" && g.Unit != "" {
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
	if u := unitOf(cg); u != "" && !isSessionScope(cg) {
		return u, u, cg
	}
	if p.Exe != "" {
		return "exe:" + p.Exe, "", cg
	}
	return "comm:" + p.Comm, "", cg
}

func unitOf(cgroupPath string) string {
	if cgroupPath == "" || cgroupPath == "/" {
		return ""
	}
	for dir := cgroupPath; dir != "/" && dir != "."; dir = path.Dir(dir) {
		base := path.Base(dir)
		if strings.HasSuffix(base, ".service") || strings.HasSuffix(base, ".scope") {
			return base
		}
	}
	return ""
}

func isSessionScope(cgroupPath string) bool {
	return strings.HasPrefix(cgroupPath, "/user.slice/") && strings.HasPrefix(path.Base(cgroupPath), "session-")
}
