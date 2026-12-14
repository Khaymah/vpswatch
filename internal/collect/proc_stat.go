package collect

import (
	"time"

	"github.com/prometheus/procfs"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	userHZ    = 100
	pfKthread = 0x00200000
)

type procStat struct {
	Key         model.ProcKey
	PPID        int32
	Comm        string
	State       string
	Kthread     bool
	CPUSec      float64
	RSSBytes    uint64
	ThreadCount int
}

func readProcStat(p procfs.Proc) (procStat, error) {
	st, err := p.Stat()
	if err != nil {
		return procStat{}, err
	}
	rss := uint64(0)
	if b := st.ResidentMemory(); b > 0 {
		rss = uint64(b)
	}
	return procStat{
		Key:         model.ProcKey{PID: int32(st.PID), StartTime: st.Starttime},
		PPID:        int32(st.PPID),
		Comm:        st.Comm,
		State:       st.State,
		Kthread:     st.Flags&pfKthread != 0,
		CPUSec:      float64(st.UTime+st.STime) / userHZ,
		RSSBytes:    rss,
		ThreadCount: st.NumThreads,
	}, nil
}

func startedAt(boot time.Time, startTicks uint64) time.Time {
	return boot.Add(time.Duration(startTicks) * time.Second / userHZ)
}
