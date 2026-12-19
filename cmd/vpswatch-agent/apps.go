package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/Khaymah/vpswatch/internal/alert"
	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	trafficEvery = 30 * time.Second
	appsEvery    = time.Minute
	diskTrendFor = 7 * 24 * time.Hour
	topPaths     = 10
)

func (a *agent) accessLogs() []string {
	var paths []string
	for _, v := range a.view.Inventory().Vhosts {
		if v.AccessLog != "" {
			paths = append(paths, v.AccessLog)
		}
	}
	return paths
}

func (a *agent) runTraffic(ctx context.Context) {
	every(ctx, 20*time.Second, trafficEvery, func(time.Time) { a.tailer.Poll(a.accessLogs()) })
}

func (a *agent) runApps(ctx context.Context) {
	every(ctx, 25*time.Second, appsEvery, func(now time.Time) { a.buildApps(ctx, now) })
}

func (a *agent) knownApps(ctx context.Context) map[string]model.AppRecord {
	if a.store != nil {
		recs, err := a.store.AppRecords(ctx)
		if err == nil {
			return recs
		}
		slog.Warn("app registry", "err", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.appRecords
}

func (a *agent) buildApps(ctx context.Context, now time.Time) {
	snap, inv, conf := a.view.Snapshot(), a.view.Inventory(), a.conf()
	if inv.At.IsZero() {
		return
	}
	traffic := map[string]model.Traffic{}
	for _, p := range a.accessLogs() {
		if t, ok := a.tailer.Summary(p, now, topPaths); ok {
			traffic[p] = t
		}
	}
	a.mu.Lock()
	stats, trend := a.groupStats, a.diskTrend
	a.mu.Unlock()
	apps := analyze.Apps(analyze.AppsInput{
		Now: now, Groups: snap.Groups, Stats: stats, Inventory: inv, Traffic: traffic,
		Known: a.knownApps(ctx), HostMemTotalBytes: snap.Host.Mem.TotalBytes,
		UnusedAfter: time.Duration(conf.Insights.UnusedAfterDays) * 24 * time.Hour, BootAt: snap.Host.BootTime,
	})
	a.detectChanges(now, apps, snap)
	recs := analyze.AppRecords(apps)
	if a.store != nil {
		if err := a.store.SaveAppRecords(ctx, recs, now); err != nil {
			slog.Warn("save app registry", "err", err)
		}
	} else {
		byID := make(map[string]model.AppRecord, len(recs))
		for _, r := range recs {
			byID[r.ID] = r
		}
		a.mu.Lock()
		a.appRecords = byID
		a.mu.Unlock()
	}
	projects := make(map[string][]string, len(conf.Projects))
	for _, p := range conf.Projects {
		projects[p.Name] = p.Apps
	}
	a.mu.Lock()
	watched, since := analyze.Watches(analyze.WatchInput{Now: now, Apps: apps, Projects: projects, Watches: conf.Watches, Since: a.watchSince})
	a.watchSince = since
	a.mu.Unlock()
	insights := analyze.Insights(analyze.InsightsInput{
		Now: now, Apps: apps, Findings: a.view.Findings(), FileAudit: a.view.FileAudit(),
		Host: snap.Host, Status: snap.Status, DiskTrend: trend,
		Channels: a.dispatch.Status(), Ignored: conf.Insights.IgnoredAt(now), Posture: a.currentPosture(), Incidents: a.view.Incidents(), Watched: watched,
	})
	overview := analyze.BuildOverview(now, apps, insights, analyze.DiskForecast(snap.Host, trend))
	if !a.evaluated.Load() || a.currentPosture().At.IsZero() {
		analyze.MarkWarming(&overview)
	}
	a.view.SetApps(apps, overview)
	a.dispatch.Insights(now, insights)
	if d := conf.Alerts.Digest; d.Enabled && a.dispatch.DigestDue(now, d.Weekday, d.Hour) {
		a.dispatch.Digest(now, alert.FromInsight(analyze.Digest(overview), "", now))
	}
}
