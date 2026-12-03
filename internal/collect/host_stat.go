package collect

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type CPUTimes struct {
	User, Nice, System, Idle, IOWait, IRQ, SoftIRQ, Steal uint64
}

func (c CPUTimes) Total() uint64 {
	return c.User + c.Nice + c.System + c.Idle + c.IOWait + c.IRQ + c.SoftIRQ + c.Steal
}

type HostStat struct {
	CPU      CPUTimes
	CPUCount int
	BootTime time.Time
}

var ErrBadFormat = errors.New("collect: bad format")

func ReadHostStat(src Source) (HostStat, error) {
	b, err := src.ReadFile("proc/stat")
	if err != nil {
		return HostStat{}, fmt.Errorf("collect: read proc/stat: %w", err)
	}
	var hs HostStat
	found := false
	eachLine(b, func(line string) {
		f := strings.Fields(line)
		if len(f) == 0 {
			return
		}
		switch {
		case f[0] == "cpu":
			hs.CPU = parseCPUTimes(f[1:])
			found = true
		case strings.HasPrefix(f[0], "cpu"):
			hs.CPUCount++
		case f[0] == "btime" && len(f) > 1:
			hs.BootTime = time.Unix(int64(parseUint(f[1])), 0)
		}
	})
	if !found {
		return HostStat{}, fmt.Errorf("collect: parse proc/stat: %w", ErrBadFormat)
	}
	return hs, nil
}

func parseCPUTimes(f []string) CPUTimes {
	v := make([]uint64, 8)
	for i := 0; i < len(f) && i < 8; i++ {
		v[i] = parseUint(f[i])
	}
	return CPUTimes{User: v[0], Nice: v[1], System: v[2], Idle: v[3], IOWait: v[4], IRQ: v[5], SoftIRQ: v[6], Steal: v[7]}
}

func CPUBreakdownBetween(prev, cur CPUTimes) model.CPUBreakdown {
	total := float64(sub(cur.Total(), prev.Total()))
	if total == 0 {
		return model.CPUBreakdown{}
	}
	pct := func(a, b uint64) float64 { return float64(sub(a, b)) / total * 100 }
	return model.CPUBreakdown{
		UserPct:    pct(cur.User, prev.User),
		NicePct:    pct(cur.Nice, prev.Nice),
		SystemPct:  pct(cur.System, prev.System),
		IRQPct:     pct(cur.IRQ, prev.IRQ),
		SoftIRQPct: pct(cur.SoftIRQ, prev.SoftIRQ),
		IOWaitPct:  pct(cur.IOWait, prev.IOWait),
		StealPct:   pct(cur.Steal, prev.Steal),
		IdlePct:    pct(cur.Idle, prev.Idle),
	}
}

func sub(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}
