package collect

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/prometheus/procfs"

	"github.com/Khaymah/vpswatch/internal/model"
)

type Loop struct {
	src     Source
	now     func() time.Time
	prevAt  time.Time
	prevCPU procfs.CPUStat
	procs   map[model.ProcKey]*procState
	cgroups map[string]cgroupPrev
	gen     uint64
}

type tick struct {
	at       time.Time
	prevAt   time.Time
	interval time.Duration
	boot     time.Time
	cpuCount int
	slow     bool
	listen   map[uint64]uint16
}

type Ticks struct {
	Fast time.Duration
	Slow time.Duration
}

func New(src Source) *Loop {
	return &Loop{
		src:     src,
		now:     time.Now,
		procs:   map[model.ProcKey]*procState{},
		cgroups: map[string]cgroupPrev{},
	}
}

var ErrBadTicks = errors.New("collect: fast tick must be positive")

type PartialError struct {
	Errs []error
}

func (e *PartialError) Error() string {
	return "collect: partial snapshot: " + errors.Join(e.Errs...).Error()
}

func (e *PartialError) Unwrap() []error {
	return e.Errs
}

func (c *Loop) Run(ctx context.Context, t Ticks, emit func(model.Snapshot, error)) error {
	if t.Fast <= 0 {
		return ErrBadTicks
	}
	every := max(1, int(t.Slow/t.Fast))
	tk := time.NewTicker(t.Fast)
	defer tk.Stop()
	for n := 0; ; n++ {
		emit(c.Collect(n%every == 0))
		if ctx.Err() != nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
		}
	}
}

func (c *Loop) Collect(slow bool) (model.Snapshot, error) {
	t, host, err := c.readHost(slow)
	if err != nil {
		return model.Snapshot{}, err
	}
	var partial []error
	procs, added, exited, err := c.collectProcs(t, &partial)
	if err != nil {
		return model.Snapshot{}, err
	}
	snap := model.Snapshot{
		At:          t.at,
		Interval:    t.interval,
		Host:        host,
		Cgroups:     c.collectCgroups(t, procs, &partial),
		Procs:       procs,
		NewProcs:    added,
		ExitedProcs: exited,
	}
	if len(partial) > 0 {
		return snap, &PartialError{Errs: partial}
	}
	return snap, nil
}

func (c *Loop) readHost(slow bool) (tick, model.Host, error) {
	at := c.now()
	hs, err := c.src.readHostStat()
	if err != nil {
		return tick{}, model.Host{}, err
	}
	t := tick{at: at, prevAt: c.prevAt, boot: hs.BootTime, cpuCount: hs.CPUCount, slow: slow}
	host := model.Host{At: at, BootTime: hs.BootTime, CPUCount: hs.CPUCount}
	if !c.prevAt.IsZero() {
		t.interval = at.Sub(c.prevAt)
		host.CPU = cpuBreakdown(c.prevCPU, hs.CPU)
	}
	if host.Mem, err = c.src.readMemInfo(); err != nil {
		return tick{}, model.Host{}, err
	}
	if host.Load, err = c.src.readLoadAvg(); err != nil {
		return tick{}, model.Host{}, err
	}
	if host.Pressure, err = c.src.readPressure(); err != nil {
		return tick{}, model.Host{}, err
	}
	if slow {
		if t.listen, err = c.src.readListenInodes(); err != nil {
			return tick{}, model.Host{}, fmt.Errorf("collect: listen sockets: %w", err)
		}
	}
	c.prevAt, c.prevCPU = at, hs.CPU
	return t, host, nil
}
