package analyze

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type fixturePoint struct {
	Busy   float64            `json:"busy"`
	IOWait float64            `json:"iowait"`
	Steal  float64            `json:"steal"`
	Groups map[string]float64 `json:"groups"`
	New    []int32            `json:"new"`
}

var t0 = time.Unix(1764600000, 0)

func loadSeries(t *testing.T, name string) []model.Snapshot {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var pts []fixturePoint
	if err := json.Unmarshal(b, &pts); err != nil {
		t.Fatal(err)
	}
	out := make([]model.Snapshot, len(pts))
	for i, p := range pts {
		s := model.Snapshot{At: t0.Add(time.Duration(i+1) * time.Second), Interval: time.Second}
		s.Host.CPU = model.CPUBreakdown{UserPct: p.Busy, IOWaitPct: p.IOWait, StealPct: p.Steal, IdlePct: 100 - p.Busy - p.IOWait - p.Steal}
		for k, v := range p.Groups {
			s.Groups = append(s.Groups, model.Group{Key: k, Kind: "test", CPUPct: v})
		}
		for _, pid := range p.New {
			key := model.ProcKey{PID: pid, StartTime: 1}
			s.NewProcs = append(s.NewProcs, key)
			s.Procs = append(s.Procs, model.Proc{Key: key, Comm: "stress", Cmdline: []string{"stress", "--cpu", "2"}})
		}
		out[i] = s
	}
	return out
}

func run(t *testing.T, name string) (opened, closed []model.Incident) {
	d := NewDetector(DefaultSpikeConfig())
	for _, s := range loadSeries(t, name) {
		inc, ch := d.Observe(s)
		switch ch {
		case ChangeOpened:
			opened = append(opened, inc)
		case ChangeClosed:
			closed = append(closed, inc)
		}
	}
	return opened, closed
}

func TestDetector_Observe_CPUBurnNamesCulprit(t *testing.T) {
	opened, closed := run(t, "cpu_burn.json")
	if len(opened) != 1 || len(closed) != 1 {
		t.Fatalf("opened=%d closed=%d", len(opened), len(closed))
	}
	inc := closed[0]
	if inc.Cause != model.CauseCPU || inc.PeakCPUPct != 95 {
		t.Errorf("cause=%s peak=%v", inc.Cause, inc.PeakCPUPct)
	}
	if !inc.StartedAt.Equal(t0.Add(20*time.Second)) || !inc.EndedAt.Equal(t0.Add(30*time.Second)) {
		t.Errorf("window %v → %v", inc.StartedAt.Sub(t0), inc.EndedAt.Sub(t0))
	}
	if len(inc.Culprits) == 0 || inc.Culprits[0].GroupKey != "exe:/usr/bin/stress" || inc.Culprits[0].SharePct < 80 {
		t.Errorf("culprits %+v", inc.Culprits)
	}
	if len(inc.NewProcs) != 1 || inc.NewProcs[0].Key.PID != 950 {
		t.Errorf("new procs %+v", inc.NewProcs)
	}
	if inc.BaseCPUPct < 14 || inc.BaseCPUPct > 16 {
		t.Errorf("baseline %v", inc.BaseCPUPct)
	}
}

func TestDetector_Observe_IgnoresShortBurst(t *testing.T) {
	opened, _ := run(t, "short_burst.json")
	if len(opened) != 0 {
		t.Errorf("short burst opened %d incidents", len(opened))
	}
}

func TestDetector_Observe_IOWaitCause(t *testing.T) {
	_, closed := run(t, "iowait.json")
	if len(closed) != 1 || closed[0].Cause != model.CauseIOWait {
		t.Fatalf("closed %+v", closed)
	}
}

func TestDetector_Observe_StealCause(t *testing.T) {
	_, closed := run(t, "steal.json")
	if len(closed) != 1 || closed[0].Cause != model.CauseSteal {
		t.Fatalf("closed %+v", closed)
	}
}

func TestDetector_Observe_HysteresisKeepsOneIncident(t *testing.T) {
	opened, closed := run(t, "hysteresis.json")
	if len(opened) != 1 || len(closed) != 1 {
		t.Errorf("opened=%d closed=%d", len(opened), len(closed))
	}
}

func TestDetector_Observe_FirstTickIgnored(t *testing.T) {
	d := NewDetector(DefaultSpikeConfig())
	if _, ch := d.Observe(model.Snapshot{At: t0}); ch != ChangeNone {
		t.Error("zero interval should be ignored")
	}
}
