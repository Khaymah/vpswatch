package collect

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/prometheus/procfs"

	"github.com/Khaymah/vpswatch/internal/model"
)

type procState struct {
	At         time.Time
	CPUSec     float64
	IO         procIO
	Ident      procIdentity
	CgroupPath string
	Status     procStatus
	FDs        procFDs
	PSSBytes   uint64
	seenGen    uint64
}

func (c *Loop) collectProcs(t tick, partial *[]error) ([]model.Proc, []model.ProcKey, []model.ProcKey, error) {
	all, err := c.src.proc.AllProcs()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("collect: list procs: %w", err)
	}
	c.gen++
	out := make([]model.Proc, 0, len(all))
	var added []model.ProcKey
	for _, p := range all {
		st, err := readProcStat(p)
		if err != nil {
			if !isGone(err) {
				*partial = append(*partial, fmt.Errorf("collect: stat pid %d: %w", p.PID, err))
			}
			continue
		}
		proc, isNew := c.sampleProc(p, st, t)
		c.procs[st.Key].seenGen = c.gen
		out = append(out, proc)
		if isNew && !t.prevAt.IsZero() {
			added = append(added, st.Key)
		}
	}
	return out, added, c.evict(), nil
}

func (c *Loop) evict() []model.ProcKey {
	var exited []model.ProcKey
	for k, ps := range c.procs {
		if ps.seenGen != c.gen {
			exited = append(exited, k)
			delete(c.procs, k)
		}
	}
	slices.SortFunc(exited, func(a, b model.ProcKey) int { return cmp.Compare(a.PID, b.PID) })
	return exited
}

func (c *Loop) sampleProc(p procfs.Proc, st procStat, t tick) (model.Proc, bool) {
	ps, known := c.procs[st.Key]
	if !known {
		ps = &procState{}
		c.procs[st.Key] = ps
		if !st.Kthread {
			ps.Ident = readProcIdentity(p)
		}
	}
	if !st.Kthread && (!known || t.slow) {
		refreshSlow(p, ps, t)
	}
	var io procIO
	if !st.Kthread {
		io = readProcIO(p)
	}
	started := startedAt(t.boot, st.Key.StartTime)
	fresh := !known && !t.prevAt.IsZero() && started.After(t.prevAt)
	proc := buildProc(st, ps, started)
	secs := sinceSecs(ps.At, known, fresh, t)
	proc.CPUPct = cpuPct(ps.CPUSec, st.CPUSec, known, secs, t.cpuCount)
	proc.ReadBytesPerSec, proc.WriteBytesPerSec = ioRates(ps.IO, io, known, secs)
	ps.At, ps.CPUSec, ps.IO = t.at, st.CPUSec, io
	return proc, !known
}

func refreshSlow(p procfs.Proc, ps *procState, t tick) {
	if s, err := readProcStatus(p); err == nil {
		ps.Status = s
	}
	if cg := readProcCgroup(p); cg != "" {
		ps.CgroupPath = cg
	}
	if fds := readProcFDs(p, t.listen); fds.OK {
		ps.FDs = fds
	}
	ps.PSSBytes = readPSS(p)
}

func buildProc(st procStat, ps *procState, started time.Time) model.Proc {
	return model.Proc{
		Key:            st.Key,
		PPID:           st.PPID,
		UID:            ps.Status.UID,
		Comm:           st.Comm,
		Exe:            ps.Ident.Exe,
		Cmdline:        ps.Ident.Cmdline,
		CgroupPath:     ps.CgroupPath,
		State:          st.State,
		StartedAt:      started,
		IsKernelThread: st.Kthread,
		RSSBytes:       st.RSSBytes,
		PSSBytes:       ps.PSSBytes,
		SwapBytes:      ps.Status.SwapBytes,
		FDCount:        ps.FDs.Count,
		ThreadCount:    st.ThreadCount,
		ListenPorts:    ps.FDs.Ports,
	}
}
