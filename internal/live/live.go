package live

import (
	"sort"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/ring"
)

type View struct {
	mu        sync.RWMutex
	snap      model.Snapshot
	mem       model.MemReport
	history   *ring.Ring[model.HostPoint]
	incidents []model.Incident
	maxInc    int
}

func New(historyLen, maxIncidents int) *View {
	return &View{history: ring.New[model.HostPoint](historyLen), maxInc: maxIncidents}
}

func (v *View) SetSnapshot(s model.Snapshot, mem model.MemReport) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.snap, v.mem = s, mem
	if s.Interval > 0 {
		v.history.Push(model.HostPoint{
			At:           s.At,
			CPU:          s.Host.CPU,
			MemUsedBytes: s.Host.Mem.TotalBytes - s.Host.Mem.AvailableBytes,
			Load1:        s.Host.Load.Load1,
		})
	}
}

func (v *View) UpsertIncident(inc model.Incident) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i := range v.incidents {
		if v.incidents[i].ID == inc.ID {
			v.incidents[i] = inc
			return
		}
	}
	v.incidents = append([]model.Incident{inc}, v.incidents...)
	if len(v.incidents) > v.maxInc {
		v.incidents = v.incidents[:v.maxInc]
	}
}

func (v *View) SetIncidents(list []model.Incident) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.incidents = append([]model.Incident(nil), list...)
	sort.Slice(v.incidents, func(i, j int) bool { return v.incidents[i].StartedAt.After(v.incidents[j].StartedAt) })
}

func (v *View) Snapshot() model.Snapshot {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.snap
}

func (v *View) Memory() model.MemReport {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.mem
}

func (v *View) History(since time.Time) []model.HostPoint {
	v.mu.RLock()
	defer v.mu.RUnlock()
	all := v.history.Slice()
	i := sort.Search(len(all), func(i int) bool { return !all[i].At.Before(since) })
	return all[i:]
}

func (v *View) Incidents() []model.Incident {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return append([]model.Incident(nil), v.incidents...)
}

func (v *View) Incident(id int64) (model.Incident, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	for _, inc := range v.incidents {
		if inc.ID == id {
			return inc, true
		}
	}
	return model.Incident{}, false
}
