package live

import (
	"sort"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/ring"
)

const maxEvents = 500

type View struct {
	mu        sync.RWMutex
	snap      model.Snapshot
	mem       model.MemReport
	history   *ring.Ring[model.HostPoint]
	incidents []model.Incident
	maxInc    int
	services  []model.ServiceReport
	findings  []model.Finding
	inventory model.Inventory
	fileAudit model.FileAudit
	apps      []model.App
	overview  model.Overview
	events    *ring.Ring[model.Event]
}

func (v *View) SetServices(services []model.ServiceReport, findings []model.Finding) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.services, v.findings = services, findings
}

func (v *View) Services() []model.ServiceReport {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return append([]model.ServiceReport(nil), v.services...)
}

func (v *View) Findings() []model.Finding {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return append([]model.Finding(nil), v.findings...)
}

func (v *View) SetInventory(inv model.Inventory) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.inventory = inv
}

func (v *View) Inventory() model.Inventory {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.inventory
}

func New(historyLen, maxIncidents int) *View {
	return &View{history: ring.New[model.HostPoint](historyLen), maxInc: maxIncidents, events: ring.New[model.Event](maxEvents)}
}

func (v *View) SetSnapshot(s model.Snapshot, mem model.MemReport) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.snap, v.mem = s, mem
	if s.Interval > 0 {
		p := model.PointOf(s.Host)
		p.At = s.At
		v.history.Push(p)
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

func (v *View) SetFileAudit(a model.FileAudit) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.fileAudit = a
}

func (v *View) FileAudit() model.FileAudit {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.fileAudit
}

func (v *View) AddEvent(e model.Event) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.events.Push(e)
}

func (v *View) Events(since time.Time, limit int) []model.Event {
	v.mu.RLock()
	defer v.mu.RUnlock()
	var out []model.Event
	all := v.events.Slice()
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		if !all[i].At.Before(since) {
			out = append(out, all[i])
		}
	}
	return out
}

func (v *View) SetApps(apps []model.App, overview model.Overview) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.apps, v.overview = apps, overview
}

func (v *View) Apps() []model.App {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return append([]model.App{}, v.apps...)
}

func (v *View) App(id string) (model.App, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	for _, a := range v.apps {
		if a.ID == id {
			return a, true
		}
	}
	return model.App{}, false
}

func (v *View) Overview() model.Overview {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.overview
}
