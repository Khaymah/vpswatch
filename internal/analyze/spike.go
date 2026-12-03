package analyze

import (
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type SpikeConfig struct {
	ThresholdPct  float64
	MinPct        float64
	DeltaPct      float64
	HysteresisPct float64
	Sustain       time.Duration
	Recover       time.Duration
	BaselineAlpha float64
	MaxCulprits   int
	MaxNewProcs   int
}

func DefaultSpikeConfig() SpikeConfig {
	return SpikeConfig{
		ThresholdPct:  80,
		MinPct:        50,
		DeltaPct:      30,
		HysteresisPct: 10,
		Sustain:       5 * time.Second,
		Recover:       10 * time.Second,
		BaselineAlpha: 0.05,
		MaxCulprits:   5,
		MaxNewProcs:   50,
	}
}

type Change uint8

const (
	ChangeNone Change = iota
	ChangeOpened
	ChangeUpdated
	ChangeClosed
)

type groupSum struct {
	kind   model.Kind
	cpuSum float64
}

type Detector struct {
	cfg      SpikeConfig
	baseline float64
	hasBase  bool

	pendingSince time.Time
	pending      []model.Snapshot
	open         bool
	triggerPct   float64
	coldSince    time.Time

	inc      model.Incident
	samples  int
	sumBusy  float64
	sumIO    float64
	sumSteal float64
	sumTotal float64
	groups   map[string]*groupSum
	seenNew  map[model.ProcKey]struct{}
}

func NewDetector(cfg SpikeConfig) *Detector { return &Detector{cfg: cfg} }

func (d *Detector) SetConfig(cfg SpikeConfig) { d.cfg = cfg }

func ActivePct(c model.CPUBreakdown) float64 { return c.BusyPct() + c.IOWaitPct + c.StealPct }

func (d *Detector) Baseline() float64 { return d.baseline }

func (d *Detector) hot(active float64) bool {
	if active >= d.cfg.ThresholdPct {
		return true
	}
	return d.hasBase && active >= d.cfg.MinPct && active >= d.baseline+d.cfg.DeltaPct
}

func (d *Detector) Observe(s model.Snapshot) (model.Incident, Change) {
	if s.Interval == 0 {
		return model.Incident{}, ChangeNone
	}
	active := ActivePct(s.Host.CPU)
	if d.open {
		return d.observeOpen(s, active)
	}
	if !d.hot(active) {
		d.pendingSince, d.pending = time.Time{}, nil
		d.updateBaseline(active)
		return model.Incident{}, ChangeNone
	}
	if d.pendingSince.IsZero() {
		d.pendingSince = s.At.Add(-s.Interval)
		d.triggerPct = active
	}
	d.pending = append(d.pending, s)
	if s.At.Sub(d.pendingSince) < d.cfg.Sustain {
		return model.Incident{}, ChangeNone
	}
	d.start()
	return d.snapshotIncident(), ChangeOpened
}

func (d *Detector) updateBaseline(active float64) {
	if !d.hasBase {
		d.baseline, d.hasBase = active, true
		return
	}
	d.baseline += d.cfg.BaselineAlpha * (active - d.baseline)
}

func (d *Detector) start() {
	d.open = true
	d.inc = model.Incident{StartedAt: d.pendingSince, BaseCPUPct: d.baseline}
	d.samples, d.sumBusy, d.sumIO, d.sumSteal, d.sumTotal = 0, 0, 0, 0, 0
	d.groups = map[string]*groupSum{}
	d.seenNew = map[model.ProcKey]struct{}{}
	d.coldSince = time.Time{}
	for _, s := range d.pending {
		d.accumulate(s)
	}
	d.pending, d.pendingSince = nil, time.Time{}
}

func (d *Detector) observeOpen(s model.Snapshot, active float64) (model.Incident, Change) {
	cold := active < d.triggerPct-d.cfg.HysteresisPct && !(active >= d.cfg.ThresholdPct)
	if !cold {
		d.coldSince = time.Time{}
		d.accumulate(s)
		return d.snapshotIncident(), ChangeUpdated
	}
	if d.coldSince.IsZero() {
		d.coldSince = s.At.Add(-s.Interval)
	}
	if s.At.Sub(d.coldSince) < d.cfg.Recover {
		d.collectNewProcs(s)
		return d.snapshotIncident(), ChangeUpdated
	}
	inc := d.snapshotIncident()
	inc.EndedAt = d.coldSince
	d.open = false
	d.updateBaseline(active)
	return inc, ChangeClosed
}

func (d *Detector) accumulate(s model.Snapshot) {
	c := s.Host.CPU
	active := ActivePct(c)
	d.samples++
	d.sumBusy += c.BusyPct()
	d.sumIO += c.IOWaitPct
	d.sumSteal += c.StealPct
	d.sumTotal += active
	if active > d.inc.PeakCPUPct {
		d.inc.PeakCPUPct = active
		d.inc.AtPeak = c
	}
	for _, g := range s.Groups {
		if g.Kind == model.KindKernel && g.CPUPct == 0 {
			continue
		}
		gs := d.groups[g.Key]
		if gs == nil {
			gs = &groupSum{kind: g.Kind}
			d.groups[g.Key] = gs
		}
		gs.cpuSum += g.CPUPct
	}
	d.collectNewProcs(s)
}

func (d *Detector) collectNewProcs(s model.Snapshot) {
	if len(s.NewProcs) == 0 {
		return
	}
	want := make(map[model.ProcKey]struct{}, len(s.NewProcs))
	for _, k := range s.NewProcs {
		want[k] = struct{}{}
	}
	for _, p := range s.Procs {
		if len(d.inc.NewProcs) >= d.cfg.MaxNewProcs {
			return
		}
		if _, ok := want[p.Key]; !ok {
			continue
		}
		if _, dup := d.seenNew[p.Key]; dup {
			continue
		}
		d.seenNew[p.Key] = struct{}{}
		d.inc.NewProcs = append(d.inc.NewProcs, p)
	}
}

func (d *Detector) snapshotIncident() model.Incident {
	inc := d.inc
	if d.samples > 0 {
		n := float64(d.samples)
		inc.AvgCPUPct = d.sumTotal / n
		inc.Cause = causeOf(d.sumBusy/n, d.sumIO/n, d.sumSteal/n)
	}
	inc.Culprits = d.culprits()
	inc.NewProcs = append([]model.Proc(nil), d.inc.NewProcs...)
	return inc
}

func causeOf(busy, iowait, steal float64) model.Cause {
	switch {
	case busy == 0 && iowait == 0 && steal == 0:
		return model.CauseUnknown
	case steal > busy && steal >= iowait:
		return model.CauseSteal
	case iowait > busy:
		return model.CauseIOWait
	default:
		return model.CauseCPU
	}
}

func (d *Detector) culprits() []model.Culprit {
	if d.samples == 0 {
		return nil
	}
	n := float64(d.samples)
	total := 0.0
	out := make([]model.Culprit, 0, len(d.groups))
	for key, gs := range d.groups {
		avg := gs.cpuSum / n
		if avg <= 0 {
			continue
		}
		total += avg
		out = append(out, model.Culprit{GroupKey: key, Kind: gs.kind, CPUPct: avg})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CPUPct != out[j].CPUPct {
			return out[i].CPUPct > out[j].CPUPct
		}
		return out[i].GroupKey < out[j].GroupKey
	})
	for i := range out {
		out[i].SharePct = out[i].CPUPct / total * 100
	}
	if len(out) > d.cfg.MaxCulprits {
		out = out[:d.cfg.MaxCulprits]
	}
	return out
}
