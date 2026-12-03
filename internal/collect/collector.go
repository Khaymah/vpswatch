package collect

import (
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type Options struct {
	ClockTicks    uint64
	SlowEvery     time.Duration
	CmdlineFilter func([]string) []string
}

type procPrev struct {
	cpuTicks   uint64
	readBytes  uint64
	writeBytes uint64
}

type procStatic struct {
	exe        string
	cmdline    []string
	cgroupPath string
}

type Collector struct {
	src       Source
	opts      Options
	hasCgroup bool

	prevAt      time.Time
	prevHost    CPUTimes
	prevProcs   map[model.ProcKey]procPrev
	prevCgroups map[string]uint64
	static      map[model.ProcKey]procStatic
	pss         map[model.ProcKey]uint64
	ports       map[model.ProcKey][]uint16
	lastSlow    time.Time
}

func New(src Source, opts Options) *Collector {
	if opts.ClockTicks == 0 {
		opts.ClockTicks = 100
	}
	if opts.SlowEvery == 0 {
		opts.SlowEvery = 10 * time.Second
	}
	return &Collector{
		src:         src,
		opts:        opts,
		hasCgroup:   HasCgroupV2(src),
		prevProcs:   map[model.ProcKey]procPrev{},
		prevCgroups: map[string]uint64{},
		static:      map[model.ProcKey]procStatic{},
		pss:         map[model.ProcKey]uint64{},
		ports:       map[model.ProcKey][]uint16{},
	}
}

func (c *Collector) HasCgroupV2() bool { return c.hasCgroup }

func (c *Collector) Collect(now time.Time) (model.Snapshot, error) {
	hs, err := ReadHostStat(c.src)
	if err != nil {
		return model.Snapshot{}, err
	}
	mem, err := ReadMemInfo(c.src)
	if err != nil {
		return model.Snapshot{}, err
	}
	load, _ := ReadLoadAvg(c.src)
	pressure, _ := ReadPressure(c.src)

	first := c.prevAt.IsZero()
	interval := now.Sub(c.prevAt)
	if first {
		interval = 0
	}
	cpuCount := hs.CPUCount
	if cpuCount == 0 {
		cpuCount = 1
	}
	snap := model.Snapshot{
		At:       now,
		Interval: interval,
		Host: model.Host{
			At:       now,
			BootTime: hs.BootTime,
			CPUCount: cpuCount,
			Mem:      mem,
			Load:     load,
			Pressure: pressure,
		},
	}
	if !first {
		snap.Host.CPU = CPUBreakdownBetween(c.prevHost, hs.CPU)
	}

	slow := now.Sub(c.lastSlow) >= c.opts.SlowEvery
	prevProcs := c.prevProcs
	procs, err := c.collectProcs(hs, interval, cpuCount)
	if err != nil {
		return model.Snapshot{}, err
	}
	if slow {
		c.refreshSlow(procs)
		c.lastSlow = now
	}
	for i := range procs {
		procs[i].PSSBytes = c.pss[procs[i].Key]
		procs[i].Ports = c.ports[procs[i].Key]
	}
	snap.Procs = procs
	if !first {
		snap.NewProcs, snap.ExitedProcs = diffKeys(prevProcs, c.prevProcs)
	}
	snap.Cgroups = c.collectCgroups(procs, interval, cpuCount)

	c.prevAt = now
	c.prevHost = hs.CPU
	return snap, nil
}

func (c *Collector) collectProcs(hs HostStat, interval time.Duration, cpuCount int) ([]model.Proc, error) {
	pids, err := ListPIDs(c.src)
	if err != nil {
		return nil, err
	}
	secs := interval.Seconds()
	next := make(map[model.ProcKey]procPrev, len(pids))
	procs := make([]model.Proc, 0, len(pids))
	for _, pid := range pids {
		st, err := ReadProcStat(c.src, pid)
		if err != nil {
			continue
		}
		key := model.ProcKey{PID: pid, StartTime: st.StartTicks}
		p := model.Proc{
			Key:            key,
			PPID:           st.PPID,
			Comm:           st.Comm,
			State:          st.State,
			StartedAt:      hs.BootTime.Add(time.Duration(st.StartTicks) * time.Second / time.Duration(c.opts.ClockTicks)),
			IsKernelThread: st.IsKernelThd,
			ThreadCount:    st.NumThreads,
		}
		cur := procPrev{cpuTicks: st.CPUTicks()}
		if !st.IsKernelThd {
			if status, err := ReadProcStatus(c.src, pid); err == nil {
				p.UID, p.RSSBytes, p.SwapBytes = status.UID, status.RSSBytes, status.SwapBytes
			}
			if io, err := ReadProcIO(c.src, pid); err == nil {
				cur.readBytes, cur.writeBytes = io.ReadBytes, io.WriteBytes
			}
			p.FDCount, _ = CountFDs(c.src, pid)
			s := c.staticFor(key)
			p.Exe, p.Cmdline, p.CgroupPath = s.exe, s.cmdline, s.cgroupPath
		}
		if prev, ok := c.prevProcs[key]; ok && secs > 0 {
			p.CPUPct = float64(sub(cur.cpuTicks, prev.cpuTicks)) / float64(c.opts.ClockTicks) / secs / float64(cpuCount) * 100
			p.ReadBytesPerSec = float64(sub(cur.readBytes, prev.readBytes)) / secs
			p.WriteBytesPerSec = float64(sub(cur.writeBytes, prev.writeBytes)) / secs
		}
		next[key] = cur
		procs = append(procs, p)
	}
	for k := range c.static {
		if _, ok := next[k]; !ok {
			delete(c.static, k)
			delete(c.pss, k)
			delete(c.ports, k)
		}
	}
	c.prevProcs = next
	return procs, nil
}

func (c *Collector) staticFor(key model.ProcKey) procStatic {
	if s, ok := c.static[key]; ok {
		return s
	}
	var s procStatic
	s.exe, _ = ReadExe(c.src, key.PID)
	s.cmdline, _ = ReadCmdline(c.src, key.PID)
	if c.opts.CmdlineFilter != nil {
		s.cmdline = c.opts.CmdlineFilter(s.cmdline)
	}
	s.cgroupPath, _ = ReadCgroupPath(c.src, key.PID)
	c.static[key] = s
	return s
}

func (c *Collector) refreshSlow(procs []model.Proc) {
	inodeToPort := map[uint64]uint16{}
	if ls, err := ReadListeners(c.src); err == nil {
		for _, l := range ls {
			inodeToPort[l.Inode] = l.Port
		}
	}
	for _, p := range procs {
		if p.IsKernelThread {
			continue
		}
		if pss, err := ReadPSS(c.src, p.Key.PID); err == nil {
			c.pss[p.Key] = pss
		}
		if len(inodeToPort) == 0 {
			delete(c.ports, p.Key)
			continue
		}
		inodes, err := SocketInodes(c.src, p.Key.PID)
		if err != nil {
			continue
		}
		c.ports[p.Key] = portsFor(inodes, inodeToPort)
	}
}

func portsFor(inodes []uint64, inodeToPort map[uint64]uint16) []uint16 {
	set := map[uint16]struct{}{}
	for _, in := range inodes {
		if port, ok := inodeToPort[in]; ok {
			set[port] = struct{}{}
		}
	}
	if len(set) == 0 {
		return nil
	}
	out := make([]uint16, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func diffKeys(prev, cur map[model.ProcKey]procPrev) (added, exited []model.ProcKey) {
	for k := range cur {
		if _, ok := prev[k]; !ok {
			added = append(added, k)
		}
	}
	for k := range prev {
		if _, ok := cur[k]; !ok {
			exited = append(exited, k)
		}
	}
	return added, exited
}

func (c *Collector) collectCgroups(procs []model.Proc, interval time.Duration, cpuCount int) []model.Cgroup {
	if !c.hasCgroup {
		return nil
	}
	paths := map[string]struct{}{}
	for _, p := range procs {
		if p.CgroupPath != "" {
			paths[p.CgroupPath] = struct{}{}
		}
	}
	secs := interval.Seconds()
	next := make(map[string]uint64, len(paths))
	out := make([]model.Cgroup, 0, len(paths))
	for path := range paths {
		st, err := ReadCgroup(c.src, path)
		if err != nil {
			continue
		}
		cg := model.Cgroup{Path: path, Mem: st.Mem}
		if prev, ok := c.prevCgroups[path]; ok && secs > 0 {
			cg.CPUPct = float64(sub(st.UsageUsec, prev)) / 1e6 / secs / float64(cpuCount) * 100
		}
		next[path] = st.UsageUsec
		out = append(out, cg)
	}
	c.prevCgroups = next
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
