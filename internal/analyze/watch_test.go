package analyze

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestWatches_FireAfterTheirDurationAndForgetWhenBack(t *testing.T) {
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	api := model.App{ID: "pm2:api", Name: "api", State: model.AppRunning, Mem: model.MemBreakdown{AnonBytes: 2 << 30}}
	w := model.Watch{ID: "w1", Target: "app:pm2:api", Metric: model.WatchRAMBytes, Op: model.WatchAbove, Value: 1 << 30, For: 5 * time.Minute, Severity: model.SeverityWarning}
	in := WatchInput{Now: t0, Apps: []model.App{api}, Watches: []model.Watch{w}}
	out, since := Watches(in)
	if len(out) != 0 || !since["w1"].Equal(t0) {
		t.Fatalf("the first breach only starts the clock: %v %v", out, since)
	}
	in.Now, in.Since = t0.Add(5*time.Minute), since
	out, since = Watches(in)
	if len(out) != 1 || out[0].ID != "watch:w1" || out[0].Severity != model.SeverityWarning || !out[0].Since.Equal(t0) {
		t.Fatalf("after five minutes the watch should fire: %+v", out)
	}
	if out[0].Items[0].AppID != "pm2:api" || out[0].Title.AR == "" || out[0].Title.EN == "" {
		t.Errorf("insight %+v", out[0])
	}
	in.Apps[0].Mem.AnonBytes = 100 << 20
	in.Now, in.Since = t0.Add(6*time.Minute), since
	out, since = Watches(in)
	if len(out) != 0 || len(since) != 0 {
		t.Errorf("back under the limit should close and forget: %v %v", out, since)
	}
}

func TestWatches_ProjectsDownAndErrorRate(t *testing.T) {
	now := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	apps := []model.App{
		{ID: "a", Name: "web", State: model.AppRunning, Domains: []model.AppDomain{{Requests24h: 100, Errors5xx24h: 12, HasTraffic: true}}},
		{ID: "b", Name: "worker", State: model.AppStopped},
		{ID: "c", Name: "quiet", State: model.AppRunning, Domains: []model.AppDomain{{Requests24h: 5, Errors5xx24h: 5, HasTraffic: true}}},
	}
	watches := []model.Watch{
		{ID: "down", Target: "project:shop", Metric: model.WatchDown, Severity: model.SeverityCritical},
		{ID: "err", Target: "app:a", Metric: model.WatchErrorPct, Op: model.WatchAbove, Value: 10, Severity: model.SeverityWarning},
		{ID: "few", Target: "app:c", Metric: model.WatchErrorPct, Op: model.WatchAbove, Value: 10, Severity: model.SeverityWarning},
		{ID: "low", Target: "project:shop", Metric: model.WatchRequests24h, Op: model.WatchBelow, Value: 500, Severity: model.SeverityInfo},
		{ID: "nolog", Target: "app:b", Metric: model.WatchRequests24h, Op: model.WatchBelow, Value: 10, Severity: model.SeverityInfo},
		{ID: "gone", Target: "app:missing", Metric: model.WatchDown, Severity: model.SeverityCritical},
	}
	out, _ := Watches(WatchInput{Now: now, Apps: apps, Projects: map[string][]string{"shop": {"a", "b"}}, Watches: watches})
	got := map[string]model.Insight{}
	for _, i := range out {
		got[i.ID] = i
	}
	if d := got["watch:down"]; len(d.Items) != 1 || d.Items[0].Subject != "worker" {
		t.Errorf("only the stopped app is listed: %+v", d)
	}
	if _, ok := got["watch:err"]; !ok {
		t.Error("12% errors on 100 requests should fire")
	}
	if _, ok := got["watch:few"]; ok {
		t.Error("too few requests to judge an error rate")
	}
	if _, ok := got["watch:low"]; !ok {
		t.Error("100 requests is below 500")
	}
	if _, ok := got["watch:nolog"]; ok {
		t.Error("an app with no access log has no visit count to judge")
	}
	if _, ok := got["watch:gone"]; ok {
		t.Error("a missing app has nothing to read")
	}
}
