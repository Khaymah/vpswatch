package collect

import (
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type Options struct {
	ClockTicks    uint64
	SlowEvery     time.Duration
	DeepEvery     time.Duration
	FDEvery       time.Duration
	CmdlineFilter func([]string) []string
	StatFS        StatFS
}

type procPrev struct {
	cpuTicks uint64
}

type procSlow struct {
	uid        uint32
	rssBytes   uint64
	swapBytes  uint64
	fdCount    int
	readBytes  uint64
	writeBytes uint64
	ioAt       time.Time
	readRate   float64
	writeRate  float64
}

type procStatic struct {
	exe        string
	cmdline    []string
	cgroupPath string
}

type Collector struct {
	src       Source
	hot       *hotFiles
	opts      Options
	hasCgroup bool

	prevAt      time.Time
	prevHost    CPUTimes
	prevProcs   map[model.ProcKey]procPrev
	slowProcs   map[model.ProcKey]procSlow
	prevCgroups map[string]uint64
	cgroupMem   map[string]model.MemBreakdown
	static      map[model.ProcKey]procStatic
	pss         map[model.ProcKey]uint64
	ports       map[model.ProcKey][]uint16
	lastSlow    time.Time
	lastDeep    time.Time
	lastFD      time.Time
	prevNet     NetCounters
	prevDisk    DiskCounters
	hasNet      bool
	hasDisk     bool
	disks       []model.DiskUsage
}

func New(src Source, opts Options) *Collector {
	if opts.ClockTicks == 0 {
		opts.ClockTicks = 100
	}
	if opts.SlowEvery == 0 {
		opts.SlowEvery = 10 * time.Second
	}
	if opts.FDEvery == 0 {
		opts.FDEvery = time.Minute
	}
	if opts.DeepEvery == 0 {
		opts.DeepEvery = 5 * time.Minute
	}
	return &Collector{
		src:         src,
		hot:         newHotFiles(src),
		opts:        opts,
		hasCgroup:   HasCgroupV2(src),
		prevProcs:   map[model.ProcKey]procPrev{},
		slowProcs:   map[model.ProcKey]procSlow{},
		prevCgroups: map[string]uint64{},
		cgroupMem:   map[string]model.MemBreakdown{},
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
	c.collectIO(&snap.Host, interval)

	slow := now.Sub(c.lastSlow) >= c.opts.SlowEvery
	prevProcs := c.prevProcs
	procs, err := c.collectProcs(hs, interval, cpuCount, now, slow)
	if err != nil {
		return model.Snapshot{}, err
	}
	if slow {
		c.refreshSlow(procs, now)
		c.refreshDisks()
		c.lastSlow = now
	}
	snap.Host.Disks = c.disks
	for i := range procs {
		procs[i].PSSBytes = c.pss[procs[i].Key]
		procs[i].Ports = c.ports[procs[i].Key]
	}
	snap.Procs = procs
	if !first {
		snap.NewProcs, snap.ExitedProcs = diffKeys(prevProcs, c.prevProcs)
	}
	snap.Cgroups = c.collectCgroups(procs, interval, cpuCount, slow)
	c.hot.sweep()

	c.prevAt = now
	c.prevHost = hs.CPU
	return snap, nil
}

func (c *Collector) collectProcs(hs HostStat, interval time.Duration, cpuCount int, now time.Time, slow bool) ([]model.Proc, error) {
	pids, err := ListPIDs(c.src)
	if err != nil {
		return nil, err
	}
	fds := now.Sub(c.lastFD) >= c.opts.FDEvery
	if fds {
		c.lastFD = now
	}
	secs := interval.Seconds()
	next := make(map[model.ProcKey]procPrev, len(pids))
	nextSlow := make(map[model.ProcKey]procSlow, len(pids))
	procs := make([]model.Proc, 0, len(pids))
	for _, pid := range pids {
		b, err := c.hot.read(c.src, procPath(pid, "stat"))
		if err != nil {
			continue
		}
		st, err := parseProcStat(pid, string(b))
		if err != nil {
			continue
		}
		key := model.ProcKey{PID: pid, StartTime: st.StartTicks}
		p := model.Proc{
			Key:            key,
			PPID:           st.PPID,
			Comm:           model.PlainText(st.Comm, 32),
			State:          st.State,
			StartedAt:      hs.BootTime.Add(time.Duration(st.StartTicks) * time.Second / time.Duration(c.opts.ClockTicks)),
			IsKernelThread: st.IsKernelThd,
			ThreadCount:    st.NumThreads,
		}
		cur := procPrev{cpuTicks: st.CPUTicks()}
		if !st.IsKernelThd {
			sl, seen := c.slowProcs[key]
			if slow || !seen {
				sl = c.readSlowProc(pid, sl, seen, now, fds)
			}
			nextSlow[key] = sl
			p.UID, p.RSSBytes, p.SwapBytes, p.FDCount = sl.uid, sl.rssBytes, sl.swapBytes, sl.fdCount
			p.ReadBytesPerSec, p.WriteBytesPerSec = sl.readRate, sl.writeRate
			s := c.staticFor(key)
			p.Exe, p.Cmdline, p.CgroupPath = s.exe, s.cmdline, s.cgroupPath
		}
		if prev, ok := c.prevProcs[key]; ok && secs > 0 {
			p.CPUPct = float64(sub(cur.cpuTicks, prev.cpuTicks)) / float64(c.opts.ClockTicks) / secs / float64(cpuCount) * 100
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
	c.slowProcs = nextSlow
	return procs, nil
}

func (c *Collector) readSlowProc(pid int32, prev procSlow, seen bool, now time.Time, fds bool) procSlow {
	s := prev
	if status, err := ReadProcStatus(c.src, pid); err == nil {
		s.uid, s.rssBytes, s.swapBytes = status.UID, status.RSSBytes, status.SwapBytes
	}
	s.readRate, s.writeRate = 0, 0
	if io, err := ReadProcIO(c.src, pid); err == nil {
		if secs := now.Sub(prev.ioAt).Seconds(); seen && !prev.ioAt.IsZero() && secs > 0 {
			s.readRate = float64(sub(io.ReadBytes, prev.readBytes)) / secs
			s.writeRate = float64(sub(io.WriteBytes, prev.writeBytes)) / secs
		}
		s.readBytes, s.writeBytes, s.ioAt = io.ReadBytes, io.WriteBytes, now
	}
	if fds || !seen {
		s.fdCount, _ = CountFDs(c.src, pid)
	}
	return s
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

func (c *Collector) refreshSlow(procs []model.Proc, now time.Time) {
	deep := now.Sub(c.lastDeep) >= c.opts.DeepEvery
	if deep {
		c.lastDeep = now
	}
	var inodeToPort map[uint64]uint16
	for _, p := range procs {
		if p.IsKernelThread {
			continue
		}
		if _, known := c.pss[p.Key]; deep || !known {
			pss, _ := ReadPSS(c.src, p.Key.PID)
			c.pss[p.Key] = pss
		}
		if _, known := c.ports[p.Key]; known && !deep {
			continue
		}
		if inodeToPort == nil {
			inodeToPort = c.listenerInodes()
		}
		c.ports[p.Key] = nil
		if len(inodeToPort) == 0 {
			continue
		}
		if inodes, err := SocketInodes(c.src, p.Key.PID); err == nil {
			c.ports[p.Key] = portsFor(inodes, inodeToPort)
		}
	}
}

func (c *Collector) listenerInodes() map[uint64]uint16 {
	out := map[uint64]uint16{}
	if ls, err := ReadListeners(c.src); err == nil {
		for _, l := range ls {
			out[l.Inode] = l.Port
		}
	}
	return out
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

func (c *Collector) collectCgroups(procs []model.Proc, interval time.Duration, cpuCount int, slow bool) []model.Cgroup {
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
	nextMem := make(map[string]model.MemBreakdown, len(paths))
	out := make([]model.Cgroup, 0, len(paths))
	for path := range paths {
		b, err := c.hot.read(c.src, cgroupDir(path)+"/cpu.stat")
		if err != nil {
			continue
		}
		usec := parseCgroupCPU(b)
		mem, known := c.cgroupMem[path]
		if slow || !known {
			if mem, err = ReadCgroupMem(c.src, path); err != nil {
				continue
			}
		}
		cg := model.Cgroup{Path: path, Mem: mem}
		if prev, ok := c.prevCgroups[path]; ok && secs > 0 {
			cg.CPUPct = float64(sub(usec, prev)) / 1e6 / secs / float64(cpuCount) * 100
		}
		next[path] = usec
		nextMem[path] = mem
		out = append(out, cg)
	}
	c.prevCgroups = next
	c.cgroupMem = nextMem
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

func (c *Collector) collectIO(h *model.Host, interval time.Duration) {
	secs := interval.Seconds()
	if n, err := ReadNetDev(c.src); err == nil {
		if c.hasNet && secs > 0 {
			h.Net = model.NetIO{RxBytesPerSec: float64(sub(n.RxBytes, c.prevNet.RxBytes)) / secs, TxBytesPerSec: float64(sub(n.TxBytes, c.prevNet.TxBytes)) / secs}
		}
		c.prevNet, c.hasNet = n, true
	}
	if d, err := ReadDiskStats(c.src); err == nil {
		if c.hasDisk && secs > 0 {
			h.DiskIO = model.DiskIO{ReadBytesPerSec: float64(sub(d.ReadBytes, c.prevDisk.ReadBytes)) / secs, WriteBytesPerSec: float64(sub(d.WriteBytes, c.prevDisk.WriteBytes)) / secs}
		}
		c.prevDisk, c.hasDisk = d, true
	}
}

func (c *Collector) refreshDisks() {
	if c.opts.StatFS == nil {
		return
	}
	if disks, err := ReadDisks(c.src, c.opts.StatFS); err == nil {
		c.disks = disks
	}
}
