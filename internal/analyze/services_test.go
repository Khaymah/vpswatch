package analyze

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func byKey(rs []model.ServiceReport) map[string]model.ServiceReport {
	m := map[string]model.ServiceReport{}
	for _, r := range rs {
		m[r.GroupKey] = r
	}
	return m
}

func TestServices_UsageVerdicts(t *testing.T) {
	now := t0.Add(48 * time.Hour)
	day := Stats(series(24*60, time.Minute, func(int) model.GroupPoint { return model.GroupPoint{CPUPct: 0.01} }))
	busy := Stats(series(24*60, time.Minute, func(int) model.GroupPoint { return model.GroupPoint{CPUPct: 3} }))
	in := ServicesInput{
		Now: now,
		Groups: []model.Group{
			{Key: "web.service", Unit: "web.service", Kind: "node", Ports: []uint16{3000}},
			{Key: "quiet.service", Unit: "quiet.service", Kind: "redis", Ports: []uint16{6379}},
			{Key: "busy.service", Unit: "busy.service", Kind: "java"},
			{Key: "exe:/opt/miner", Kind: model.KindUnknown},
			{Key: "session-1.scope", Unit: "session-1.scope", Kind: model.KindUserSession},
			{Key: "kernel", Kind: model.KindKernel},
			{Key: "pm2:api", Kind: "node"},
		},
		Stats: map[string]GroupStats{"web.service": day, "quiet.service": day, "busy.service": busy},
		Inventory: model.Inventory{
			Units:  []model.Unit{{Name: "web.service", ActiveState: "active", SubState: "running"}, {Name: "broken.service", ActiveState: "failed", SubState: "failed", NRestarts: 5}},
			Vhosts: []model.Vhost{{ServerNames: []string{"app.example.com"}, UpstreamPorts: []uint16{3000}, LastRequestAt: now.Add(-time.Hour)}, {ServerNames: []string{"gone.example.com"}, UpstreamPorts: []uint16{8081}}},
			PM2: []model.PM2App{
				{Name: "worker", Owner: "deploy"},
				{Name: "api", Owner: "deploy", DaemonRunning: true, PIDs: []int32{42}},
				{Name: "stopped", Owner: "deploy", DaemonRunning: true},
			},
		},
		Findings: []model.Finding{{GroupKey: "busy.service", Rule: RuleCPUSpin, Verdict: model.VerdictWasteful}},
	}
	got := byKey(Services(in))
	want := map[string]model.Usage{
		"web.service":            model.UsageActive,
		"quiet.service":          model.UsageIdle,
		"busy.service":           model.UsageActive,
		"exe:/opt/miner":         model.UsageOrphan,
		"session-1.scope":        model.UsageActive,
		"broken.service":         model.UsageDead,
		"vhost:gone.example.com": model.UsageDead,
		"pm2:worker":             model.UsageDead,
		"pm2:stopped":            model.UsageDead,
		"pm2:api":                model.UsageUnknown,
	}
	if len(got) != len(want) {
		t.Errorf("got %d reports: %v", len(got), got)
	}
	for k, u := range want {
		if got[k].Usage != u {
			t.Errorf("%s: usage %s (%s), want %s", k, got[k].Usage, got[k].UsageReason.EN, u)
		}
		if r := got[k].UsageReason; r.AR == "" || r.EN == "" {
			t.Errorf("%s: reason missing a language: %+v", k, r)
		}
	}
	if got["web.service"].Vhosts[0] != "app.example.com" || got["web.service"].Verdict != model.VerdictOK {
		t.Errorf("web %+v", got["web.service"])
	}
	if got["busy.service"].Verdict != model.VerdictWasteful {
		t.Errorf("busy verdict %s", got["busy.service"].Verdict)
	}
}

func TestRestartTracker_InWindow(t *testing.T) {
	r := NewRestartTracker(24 * time.Hour)
	r.Observe(t0, []model.Unit{{Name: "a", NRestarts: 2}})
	r.Observe(t0.Add(time.Hour), []model.Unit{{Name: "a", NRestarts: 6}})
	if got := r.InWindow("a"); got != 4 {
		t.Errorf("got %d", got)
	}
	r.Observe(t0.Add(30*time.Hour), []model.Unit{{Name: "a", NRestarts: 6}})
	if got := r.InWindow("a"); got != 0 {
		t.Errorf("after window got %d", got)
	}
}
