package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestAppAnalysis_ProcessTreeDiskAndBursts(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	k := func(pid int32) model.ProcKey { return model.ProcKey{PID: pid, StartTime: uint64(pid)} }
	app := model.App{ID: "pm2:shop", Name: "shop", Dir: "/www/wwwroot/shop", GroupKeys: []string{"pm2:shop"}}
	procs := []model.Proc{
		{Key: k(10), PPID: 1, Comm: "node", Cmdline: []string{"node", "server.js"}, RSSBytes: 300 * mib, CPUPct: 4, FDCount: 40, ThreadCount: 11},
		{Key: k(11), PPID: 10, Comm: "node", Cmdline: []string{"node", "worker.js"}, RSSBytes: 900 * mib, CPUPct: 60},
		{Key: k(12), PPID: 10, Comm: "sharp", RSSBytes: 20 * mib},
		{Key: k(99), PPID: 1, Comm: "other", RSSBytes: 5000 * mib},
	}
	groups := []model.Group{{Key: "pm2:shop", Procs: []model.ProcKey{k(10), k(11), k(12)}}, {Key: "exe:/usr/bin/other", Procs: []model.ProcKey{k(99)}}}
	audit := model.FileAudit{
		Paths: []model.PathUsage{{Path: "/www/wwwroot/shop", Bytes: 2 * gib, HasGrowth: true, GrowthBytes7d: 100 * mib}, {Path: "/var/lib/shop", GroupKey: "pm2:shop", Bytes: gib}, {Path: "/www/wwwroot/shop-old", Bytes: 9 * gib}},
		Waste: []model.Waste{{Kind: "unrotated_log", Path: "/www/wwwroot/shop/logs/app.log", Bytes: gib}, {Kind: "backup", Path: "/www/backup/x.zip", Bytes: gib}},
	}
	traffic := []model.HourTraffic{{At: now.Add(-3 * time.Hour), Requests: 1000, Errors5xx: 3}, {At: now.Add(-2 * time.Hour), Requests: 400, Errors5xx: 120}, {At: now.Add(-time.Hour), Requests: 20, Errors5xx: 9}}
	got := AppAnalysis(AppAnalysisInput{Now: now, App: app, Procs: procs, Groups: groups, FileAudit: audit, Traffic: traffic})
	if len(got.Processes) != 3 || got.Processes[0].PID != 10 || got.Processes[1].PID != 11 || got.Processes[1].Depth != 1 || got.Processes[1].Name != "node worker.js" || got.Processes[2].PID != 12 {
		t.Errorf("process tree %+v", got.Processes)
	}
	if got.Disk.TotalBytes != 3*gib || len(got.Disk.Paths) != 2 || got.Disk.GrowthBytes7d != 100*mib || len(got.Disk.Waste) != 1 {
		t.Errorf("disk %+v", got.Disk)
	}
	if len(got.ErrorBursts) != 1 || got.ErrorBursts[0].Errors5xx != 120 {
		t.Errorf("error bursts %+v", got.ErrorBursts)
	}
	if got.Pattern != model.PatternUnknown || got.Timeline == nil || got.LogErrors == nil {
		t.Errorf("empty history: %s %v %v", got.Pattern, got.Timeline, got.LogErrors)
	}
}

func cpuSeries(start time.Time, hours int, cpu func(t time.Time) float64) []model.GroupPoint {
	var out []model.GroupPoint
	for m := 0; m < hours*4; m++ {
		at := start.Add(time.Duration(m) * 15 * time.Minute)
		out = append(out, model.GroupPoint{At: at, CPUPct: cpu(at)})
	}
	return out
}

func TestPattern_PeakSteadyQuiet(t *testing.T) {
	start := time.Date(2026, 11, 26, 0, 0, 0, 0, time.Local)
	kind, peak, text := pattern(cpuSeries(start, 7*24, func(at time.Time) float64 {
		if at.Hour() == 3 {
			return 70
		}
		return 2
	}))
	if kind != model.PatternPeak || peak != 3 || !strings.Contains(text.AR, "3:00") {
		t.Errorf("peak: %s %d %s", kind, peak, text.AR)
	}
	if kind, _, _ := pattern(cpuSeries(start, 48, func(time.Time) float64 { return 85 })); kind != model.PatternSteady {
		t.Errorf("steady: %s", kind)
	}
	if kind, _, _ := pattern(cpuSeries(start, 48, func(time.Time) float64 { return 0.2 })); kind != model.PatternQuiet {
		t.Errorf("quiet: %s", kind)
	}
	if kind, _, _ := pattern(cpuSeries(start, 3, func(time.Time) float64 { return 50 })); kind != model.PatternUnknown {
		t.Errorf("short history: %s", kind)
	}
	grid, n := heatmap(cpuSeries(start, 7*24, func(at time.Time) float64 { return float64(at.Hour()) }))
	if grid[int(start.Weekday())][5] != 5 || n[0][0] != 4 {
		t.Errorf("heatmap cell %v samples %v", grid[int(start.Weekday())][5], n[0][0])
	}
}

func TestMemoryTrend_GrowthAndStable(t *testing.T) {
	grow := memoryTrend(GroupStats{Span: 48 * time.Hour, AnonSlope: Trend{PerHour: float64(2 * mib), R2: 0.9}}, 480*mib)
	if !grow.Growing || grow.DaysUntilPressure != 10 || !strings.Contains(grow.Text.AR, "48.0 MiB") {
		t.Errorf("growing %+v", grow)
	}
	if st := memoryTrend(GroupStats{Span: 48 * time.Hour, AnonSlope: Trend{PerHour: float64(2 * mib), R2: 0.1}}, gib); st.Growing {
		t.Errorf("noisy growth reported as a trend: %+v", st)
	}
	if short := memoryTrend(GroupStats{Span: time.Hour}, gib); short.Growing || !strings.Contains(short.Text.EN, "Not enough") {
		t.Errorf("short %+v", short)
	}
}

func TestCronMatches(t *testing.T) {
	at := time.Date(2026, 12, 6, 3, 0, 0, 0, time.Local)
	yes := []string{"0 3 * * *", "*/5 * * * *", "0 3 * * 0", "0 3 * * 7", "0 1-5 * * *", "0,30 3 6 12 *", "0 3 6 * *"}
	for _, s := range yes {
		if !CronMatches(s, at) {
			t.Errorf("%q should match %s", s, at)
		}
	}
	no := []string{"1 3 * * *", "0 4 * * *", "0 3 * * 1", "*/7 * * * 1", "garbage", "0 3 * *", "@reboot", "x 3 * * *", "0 3 */0 * *"}
	for _, s := range no {
		if CronMatches(s, at) {
			t.Errorf("%q should not match", s)
		}
	}
	if !CronMatches("@daily", time.Date(2026, 12, 6, 0, 0, 0, 0, time.Local)) || !CronMatches("@hourly", at) {
		t.Error("aliases")
	}
}

func TestIncidentTrigger_Order(t *testing.T) {
	start := time.Date(2026, 12, 3, 3, 0, 20, 0, time.Local)
	cron := []model.CronEntry{{Schedule: "0 3 * * *", Command: "/usr/bin/backup"}}
	deploy := []model.Event{{At: start.Add(-4 * time.Minute), Kind: model.EventAppDeployed, Text: model.Text{AR: "تم نشر نسخة جديدة من shop", EN: "A new version of shop was deployed"}}}
	hour := start.Truncate(time.Hour)
	traffic := []model.HourTraffic{{At: hour, Requests: 900}, {At: hour.Add(-time.Hour), Requests: 100}, {At: hour.Add(-2 * time.Hour), Requests: 120}, {At: hour.Add(-3 * time.Hour), Requests: 90}}
	if got := IncidentTrigger(TriggerInput{Start: start, App: "shop", Cron: cron, Events: deploy, Traffic: traffic}); got.Kind != model.TriggerCron || !strings.Contains(got.Evidence[0], "/usr/bin/backup") {
		t.Errorf("cron first: %+v", got)
	}
	if got := IncidentTrigger(TriggerInput{Start: start, App: "shop", Events: deploy, Traffic: traffic}); got.Kind != model.TriggerChange || !strings.Contains(got.Text.AR, "نشر") {
		t.Errorf("change second: %+v", got)
	}
	old := []model.Event{{At: start.Add(-2 * time.Hour), Kind: model.EventAppDeployed}, {At: start.Add(time.Minute), Kind: model.EventAppRestarted}, {At: start.Add(-time.Minute), Kind: model.EventIncidentClosed}}
	if got := IncidentTrigger(TriggerInput{Start: start, App: "shop", Events: old, Traffic: traffic}); got.Kind != model.TriggerTraffic || !strings.Contains(got.Text.EN, "900") {
		t.Errorf("traffic third: %+v", got)
	}
	if got := IncidentTrigger(TriggerInput{Start: start, App: "shop", Traffic: traffic[1:]}); got.Kind != model.TriggerUnknown || !strings.Contains(got.Text.AR, "shop") {
		t.Errorf("unknown: %+v", got)
	}
}
