package collect

import (
	"fmt"
	"time"

	"github.com/prometheus/procfs"

	"github.com/Khaymah/vpswatch/internal/model"
)

type hostStat struct {
	BootTime time.Time
	CPU      procfs.CPUStat
	CPUCount int
}

func (s Source) readHostStat() (hostStat, error) {
	st, err := s.proc.Stat()
	if err != nil {
		return hostStat{}, fmt.Errorf("collect: read stat: %w", err)
	}
	n := len(st.CPU)
	if n == 0 {
		n = 1
	}
	return hostStat{
		BootTime: time.Unix(int64(st.BootTime), 0),
		CPU:      st.CPUTotal,
		CPUCount: n,
	}, nil
}

func cpuBreakdown(prev, cur procfs.CPUStat) model.CPUBreakdown {
	user := delta(prev.User, cur.User)
	nice := delta(prev.Nice, cur.Nice)
	system := delta(prev.System, cur.System)
	idle := delta(prev.Idle, cur.Idle)
	iowait := delta(prev.Iowait, cur.Iowait)
	irq := delta(prev.IRQ, cur.IRQ)
	softirq := delta(prev.SoftIRQ, cur.SoftIRQ)
	steal := delta(prev.Steal, cur.Steal)
	total := user + nice + system + idle + iowait + irq + softirq + steal
	if total <= 0 {
		return model.CPUBreakdown{}
	}
	pct := func(v float64) float64 { return v / total * 100 }
	return model.CPUBreakdown{
		UserPct:    pct(user),
		NicePct:    pct(nice),
		SystemPct:  pct(system),
		IRQPct:     pct(irq),
		SoftIRQPct: pct(softirq),
		IOWaitPct:  pct(iowait),
		StealPct:   pct(steal),
		IdlePct:    pct(idle),
	}
}

func delta(prev, cur float64) float64 {
	if cur < prev {
		return 0
	}
	return cur - prev
}
