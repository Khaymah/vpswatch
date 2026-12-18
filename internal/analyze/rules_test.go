package analyze

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func series(n int, step time.Duration, fn func(i int) model.GroupPoint) []model.GroupPoint {
	out := make([]model.GroupPoint, n)
	for i := range out {
		p := fn(i)
		p.At = t0.Add(time.Duration(i) * step)
		out[i] = p
	}
	return out
}

func bilingual(t *testing.T, fs map[string]model.Finding) {
	t.Helper()
	for r, f := range fs {
		if f.Evidence.AR == "" || f.Evidence.EN == "" || f.Advice.AR == "" || f.Advice.EN == "" {
			t.Errorf("%s: finding text missing a language: %+v", r, f)
		}
	}
}

func rulesOf(fs []model.Finding) map[string]model.Finding {
	m := map[string]model.Finding{}
	for _, f := range fs {
		m[f.Rule] = f
	}
	return m
}

func TestSlope_LinearGrowth(t *testing.T) {
	at := []time.Time{t0, t0.Add(time.Hour), t0.Add(2 * time.Hour)}
	tr := Slope(at, []float64{10, 20, 30})
	if math.Abs(tr.PerHour-10) > 1e-9 || math.Abs(tr.R2-1) > 1e-9 {
		t.Errorf("got %+v", tr)
	}
}

func TestPercentile(t *testing.T) {
	v := []float64{5, 1, 4, 2, 3, 6, 7, 8, 9, 10}
	if got := Percentile(v, 95); got != 10 {
		t.Errorf("p95 %v", got)
	}
	if got := Percentile(v, 50); got != 5 {
		t.Errorf("p50 %v", got)
	}
}

func TestEvaluate_MemoryLeak(t *testing.T) {
	pts := series(12*60, time.Minute, func(i int) model.GroupPoint {
		return model.GroupPoint{CPUPct: 2, Mem: model.MemBreakdown{AnonBytes: uint64(200*mib + i*mib/6)}}
	})
	fs := rulesOf(Evaluate(RuleInput{Group: model.Group{Key: "api.service", Ports: []uint16{3000}}, Stats: Stats(pts), CPUCount: 2, Now: t0}))
	bilingual(t, fs)
	f, ok := fs[RuleMemoryLeak]
	if !ok || f.Verdict != model.VerdictLeaking {
		t.Fatalf("findings %+v", fs)
	}
	if len(fs) != 1 {
		t.Errorf("unexpected extra findings %+v", fs)
	}
}

func TestEvaluate_NoisyFlatMemoryIsNotLeak(t *testing.T) {
	pts := series(12*60, time.Minute, func(i int) model.GroupPoint {
		return model.GroupPoint{CPUPct: 2, Mem: model.MemBreakdown{AnonBytes: uint64(200*mib + (i%7)*20*mib)}}
	})
	if fs := rulesOf(Evaluate(RuleInput{Group: model.Group{Ports: []uint16{80}}, Stats: Stats(pts), CPUCount: 2, Now: t0})); len(fs) != 0 {
		t.Errorf("got %+v", fs)
	}
}

func TestEvaluate_CPUSpin(t *testing.T) {
	pts := series(120, time.Minute, func(int) model.GroupPoint { return model.GroupPoint{CPUPct: 49} })
	fs := rulesOf(Evaluate(RuleInput{Group: model.Group{Ports: []uint16{1}}, Stats: Stats(pts), CPUCount: 2, Now: t0}))
	bilingual(t, fs)
	if _, ok := fs[RuleCPUSpin]; !ok {
		t.Errorf("got %+v", fs)
	}
}

func TestEvaluate_IdleHog(t *testing.T) {
	pts := series(24*60, time.Minute, func(int) model.GroupPoint {
		return model.GroupPoint{CPUPct: 0.01, Mem: model.MemBreakdown{AnonBytes: 512 * mib}}
	})
	fs := rulesOf(Evaluate(RuleInput{Group: model.Group{Key: "old.service"}, Stats: Stats(pts), CPUCount: 2, Now: t0}))
	bilingual(t, fs)
	if _, ok := fs[RuleIdleHog]; !ok {
		t.Errorf("got %+v", fs)
	}
}

func TestEvaluate_OverProvisionedFDLeakStarvedCrashLoop(t *testing.T) {
	pts := series(24*60, time.Minute, func(i int) model.GroupPoint {
		return model.GroupPoint{CPUPct: 5, FDCount: 100 + i, Mem: model.MemBreakdown{AnonBytes: 100 * mib, SwapBytes: 80 * mib}}
	})
	unit := &model.Unit{Name: "api.service", MemoryMaxBytes: 2 << 30, ActiveState: "active", SubState: "running"}
	in := RuleInput{Group: model.Group{Key: "api.service", Ports: []uint16{3000}, Mem: model.MemBreakdown{AnonBytes: 100 * mib}}, Stats: Stats(pts), Unit: unit, RestartsInWindow: 4, CPUCount: 2, HostMemPressurePct: 12, Now: t0}
	fs := rulesOf(Evaluate(in))
	bilingual(t, fs)
	for _, r := range []string{RuleOverProvisioned, RuleFDLeak, RuleStarved, RuleCrashLoop} {
		if _, ok := fs[r]; !ok {
			t.Errorf("missing %s in %+v", r, fs)
		}
	}
	if WorstVerdict(Evaluate(in)) != model.VerdictUnstable {
		t.Error("worst verdict should be unstable")
	}
}

func TestEvaluate_ShortHistoryNoFindings(t *testing.T) {
	pts := series(10, time.Minute, func(i int) model.GroupPoint {
		return model.GroupPoint{CPUPct: 50, Mem: model.MemBreakdown{AnonBytes: uint64(i * 100 * mib)}}
	})
	if fs := Evaluate(RuleInput{Stats: Stats(pts), CPUCount: 1, Now: t0}); len(fs) != 0 {
		t.Errorf("got %+v", fs)
	}
}

func TestEvaluate_FailedOnceIsNotACrashLoop(t *testing.T) {
	unit := &model.Unit{Name: "job.service", ActiveState: "failed", SubState: "failed"}
	fs := rulesOf(Evaluate(RuleInput{Group: model.Group{Key: "job.service"}, Unit: unit, Now: t0}))
	bilingual(t, fs)
	if _, ok := fs[RuleCrashLoop]; ok {
		t.Errorf("single failure reported as crash loop: %+v", fs)
	}
	if _, ok := fs[RuleUnitFailed]; !ok {
		t.Errorf("missing unit_failed: %+v", fs)
	}
	unit.SubState = "auto-restart"
	if _, ok := rulesOf(Evaluate(RuleInput{Group: model.Group{Key: "job.service"}, Unit: unit, Now: t0}))[RuleCrashLoop]; !ok {
		t.Error("auto-restart not reported as crash loop")
	}
}

func TestCrashLoopAR_NoRestartsYet(t *testing.T) {
	if got := crashLoopAR(0, "activating", "auto-restart"); strings.Contains(got, "0") {
		t.Errorf("got %q", got)
	}
	if got := crashLoopAR(2, "active", "running"); !strings.Contains(got, "مرتين") {
		t.Errorf("got %q", got)
	}
}
