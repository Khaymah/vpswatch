package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/applog"
	"github.com/Khaymah/vpswatch/internal/checks"
	"github.com/Khaymah/vpswatch/internal/collect"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	analysisWindow    = 7 * 24 * time.Hour
	timelineLimit     = 60
	maxSiteErrorLogs  = 4
	maxPHPSlowLogs    = 8
	analysisCacheFor  = 20 * time.Second
	maxCachedAnalyses = 64
	maxFDKindProcs    = 32
	maxFDKindEntries  = 4096
	maxWatchedApps    = 200
)

var (
	deployMarkers  = []string{".git/logs/HEAD", "package.json", "composer.lock"}
	packageMarkers = []string{"var/lib/dpkg/status", "var/lib/rpm/rpmdb.sqlite", "var/lib/rpm/Packages", "lib/apk/db/installed"}
)

type appMark struct {
	proc     model.ProcKey
	deployAt time.Time
}

func (a *agent) newestMod(dir string, names []string) time.Time {
	var newest time.Time
	for _, n := range names {
		fi, err := os.Stat(filepath.Join(a.cfg.Agent.ProcRoot, dir, n))
		if err == nil && fi.Mode().IsRegular() && fi.ModTime().After(newest) {
			newest = fi.ModTime()
		}
	}
	return newest
}

func oldestProc(app model.App, snap model.Snapshot) (model.ProcKey, bool) {
	keys := map[string]bool{}
	for _, k := range app.GroupKeys {
		keys[k] = true
	}
	var best model.ProcKey
	found := false
	for _, g := range snap.Groups {
		if !keys[g.Key] {
			continue
		}
		for _, k := range g.Procs {
			if !found || k.StartTime < best.StartTime || (k.StartTime == best.StartTime && k.PID < best.PID) {
				best, found = k, true
			}
		}
	}
	return best, found
}

func (a *agent) detectChanges(now time.Time, apps []model.App, snap model.Snapshot) {
	a.mu.Lock()
	defer a.mu.Unlock()
	seeded := a.appMarks != nil
	next := map[string]appMark{}
	for _, app := range apps {
		if app.System || len(next) >= maxWatchedApps {
			continue
		}
		prev, known := a.appMarks[app.ID]
		m := appMark{}
		if k, ok := oldestProc(app, snap); ok {
			m.proc = k
			if seeded && known && prev.proc.PID != 0 && prev.proc != k {
				a.emit(model.Event{At: now, Kind: model.EventAppRestarted, Severity: model.SeverityInfo, GroupKey: app.ID, Detail: app.Name + " restarted",
					Text: model.Text{AR: "أُعيد تشغيل " + app.Name, EN: app.Name + " was restarted"}})
			}
		}
		if app.Dir != "" && app.Dir != "/" {
			m.deployAt = a.newestMod(app.Dir, deployMarkers)
			if seeded && known && !prev.deployAt.IsZero() && m.deployAt.After(prev.deployAt) {
				a.emit(model.Event{At: m.deployAt, Kind: model.EventAppDeployed, Severity: model.SeverityInfo, GroupKey: app.ID, Path: app.Dir, Detail: app.Name + " code changed",
					Text: model.Text{AR: "تغيّر كود " + app.Name + " (نشر نسخة جديدة)", EN: "The code of " + app.Name + " changed (a new version was deployed)"}})
			}
		}
		next[app.ID] = m
	}
	pk := a.newestMod("", packageMarkers)
	if seeded && !a.packagesAt.IsZero() && pk.After(a.packagesAt) {
		a.emit(model.Event{At: pk, Kind: model.EventPackagesChanged, Severity: model.SeverityInfo, Detail: "system packages changed",
			Text: model.Text{AR: "تغيّرت حزم النظام (تثبيت أو تحديث)", EN: "System packages changed (an install or upgrade)"}})
	}
	a.appMarks, a.packagesAt = next, pk
}

func (a *agent) appTraffic(app model.App, now time.Time) []model.HourTraffic {
	logs := map[string]string{}
	for _, v := range a.view.Inventory().Vhosts {
		if v.AccessLog != "" {
			logs[v.File] = v.AccessLog
		}
	}
	byHour := map[int64]*model.HourTraffic{}
	seen := map[string]bool{}
	for _, d := range app.Domains {
		p := logs[d.File]
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		for _, h := range a.tailer.Hourly(p, now) {
			cur, ok := byHour[h.At.Unix()]
			if !ok {
				c := h
				byHour[h.At.Unix()] = &c
				continue
			}
			cur.Requests, cur.Bots, cur.Errors5xx = cur.Requests+h.Requests, cur.Bots+h.Bots, cur.Errors5xx+h.Errors5xx
		}
	}
	out := make([]model.HourTraffic, 0, len(byHour))
	for at := now.Add(-48 * time.Hour).Truncate(time.Hour); !at.After(now); at = at.Add(time.Hour) {
		if h, ok := byHour[at.Unix()]; ok {
			out = append(out, *h)
		}
	}
	return out
}

func (a *agent) eventsBetween(ctx context.Context, from, to time.Time, keep func(model.Event) bool, limit int) []model.Event {
	var all []model.Event
	if a.store != nil {
		if list, err := a.store.EventsBetween(ctx, from, to, 2000); err == nil {
			all = list
		}
	}
	if all == nil {
		all = a.view.Events(from, 2000)
	}
	out := []model.Event{}
	for _, e := range all {
		if !e.At.Before(from) && !e.At.After(to) && keep(e) && len(out) < limit {
			out = append(out, e)
		}
	}
	return out
}

type cachedAnalysis struct {
	at  time.Time
	out model.AppAnalysis
}

func (a *agent) appAnalysis(ctx context.Context, id string) (model.AppAnalysis, error) {
	app, ok := a.view.App(id)
	if !ok {
		return model.AppAnalysis{}, ipc.ErrNotFound
	}
	a.analysisMu.Lock()
	defer a.analysisMu.Unlock()
	if c, ok := a.analysisCache[id]; ok && time.Since(c.at) < analysisCacheFor {
		return c.out, nil
	}
	out := a.buildAnalysis(ctx, app)
	if a.analysisCache == nil || len(a.analysisCache) >= maxCachedAnalyses {
		a.analysisCache = map[string]cachedAnalysis{}
	}
	a.analysisCache[id] = cachedAnalysis{at: time.Now(), out: out}
	return out, nil
}

func (a *agent) buildAnalysis(ctx context.Context, app model.App) model.AppAnalysis {
	now := time.Now()
	snap := a.view.Snapshot()
	in := analyze.AppAnalysisInput{Now: now, App: app, Procs: snap.Procs, Groups: snap.Groups, HostMemAvailBytes: snap.Host.Mem.AvailableBytes, FileAudit: a.view.FileAudit(), Traffic: a.appTraffic(app, now)}
	keys := map[string]bool{app.ID: true}
	for _, k := range app.GroupKeys {
		keys[k] = true
	}
	if len(app.GroupKeys) > 0 {
		a.mu.Lock()
		in.Stats = a.groupStats[app.GroupKeys[0]]
		a.mu.Unlock()
		if a.store != nil {
			if pts, _, err := a.store.GroupSeries(ctx, app.GroupKeys[0], now.Add(-analysisWindow), now); err == nil {
				in.History = pts
			}
		}
	}
	in.Events = a.eventsBetween(ctx, now.Add(-analysisWindow), now, func(e model.Event) bool { return keys[e.GroupKey] }, timelineLimit)
	out := analyze.AppAnalysis(in)
	out.LogErrors, out.ErrorHours = a.appLogErrors(app, now)
	out.PHPSlow = a.appPHPSlow(app, now)
	for n := range out.Processes {
		if n == maxFDKindProcs {
			break
		}
		p := &out.Processes[n]
		if k, ok := collect.ReadFDKinds(a.cfg.Agent.ProcRoot, p.PID, maxFDKindEntries); ok {
			p.Sockets, p.Files, p.Pipes, p.FDKinds = k.Sockets, k.Files, k.Pipes, true
		}
	}
	return out
}

func (a *agent) appPHPSlow(app model.App, now time.Time) model.PHPSlow {
	out := model.PHPSlow{Top: []model.PHPSlowFunc{}}
	mine := map[string]bool{}
	for _, d := range app.Domains {
		mine[d.File] = true
	}
	var roots []string
	for _, v := range a.view.Inventory().Vhosts {
		if mine[v.File] && filepath.IsAbs(v.Root) {
			roots = append(roots, v.Root)
		}
	}
	if len(roots) == 0 {
		return out
	}
	files := 0
	for _, pattern := range applog.PHPSlowLogs {
		matches, _ := filepath.Glob(filepath.Join(a.cfg.Agent.ProcRoot, pattern))
		for _, file := range matches {
			if files == maxPHPSlowLogs {
				break
			}
			files++
			if got, err := applog.PHPSlowLog(file, roots, now); err == nil {
				out = applog.MergePHPSlow(out, got)
			}
		}
	}
	return out
}

func (a *agent) siteErrorLogs(app model.App) []string {
	mine := map[string]bool{}
	for _, d := range app.Domains {
		mine[d.File] = true
	}
	shared, own := map[string]bool{}, map[string]bool{}
	for _, v := range a.view.Inventory().Vhosts {
		if !applog.SiteLogPath(v.ErrorLog) {
			continue
		}
		if mine[v.File] {
			own[v.ErrorLog] = true
		} else {
			shared[v.ErrorLog] = true
		}
	}
	out := []string{}
	for p := range own {
		if !shared[p] {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	if len(out) > maxSiteErrorLogs {
		out = out[:maxSiteErrorLogs]
	}
	return out
}

func (a *agent) appLogErrors(app model.App, now time.Time) ([]model.LogErrorGroup, []model.HourCount) {
	out := []model.LogErrorGroup{}
	hours := map[int64]int{}
	for _, file := range a.siteErrorLogs(app) {
		groups, perHour, err := applog.SiteErrors(filepath.Join(a.cfg.Agent.ProcRoot, file), "nginx error log", now)
		if err != nil {
			continue
		}
		out = append(out, groups...)
		for _, h := range perHour {
			hours[h.At.Unix()] += h.Count
		}
	}
	for _, p := range a.view.Inventory().PM2 {
		if app.Kind != model.AppKindPM2 || p.Key() != app.ID {
			continue
		}
		for source, file := range map[string]string{"pm2 error log": p.ErrLog, "pm2 output log": p.OutLog} {
			if file == "" || !filepath.IsAbs(file) {
				continue
			}
			if groups, err := applog.Errors(filepath.Join(a.cfg.Agent.ProcRoot, file), source, p.LogUID); err == nil {
				out = append(out, groups...)
			}
		}
		break
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	perHour := make([]model.HourCount, 0, len(hours))
	for at, n := range hours {
		perHour = append(perHour, model.HourCount{At: time.Unix(at, 0), Count: n})
	}
	sort.Slice(perHour, func(i, j int) bool { return perHour[i].At.Before(perHour[j].At) })
	return out, perHour
}

const (
	impactAfter    = 5 * time.Minute
	maxImpactSites = 10
)

type incidentView struct {
	model.Incident
	App        string             `json:"app_id,omitempty"`
	Trigger    model.Trigger      `json:"trigger"`
	Before     []model.Event      `json:"before"`
	Recurrence *model.Recurrence  `json:"recurrence,omitempty"`
	During     []model.Event      `json:"during"`
	Sites      []model.SiteImpact `json:"sites"`
}

func (a *agent) incidentView(ctx context.Context, inc model.Incident) incidentView {
	out := incidentView{Incident: inc}
	now := time.Now()
	apps := a.view.Apps()
	in := analyze.TriggerInput{Start: inc.StartedAt, Cron: a.view.Inventory().Cron}
	culprit := analyze.IncidentGroup(inc)
	if culprit != "" {
		if id := analyze.AppOfGroup(apps)[culprit]; id != "" {
			out.App = id
			if app, ok := a.view.App(id); ok {
				in.App = app.Name
				in.Traffic = a.appTraffic(app, now)
			}
		}
	}
	out.Before = a.eventsBetween(ctx, inc.StartedAt.Add(-30*time.Minute), inc.StartedAt.Add(time.Minute), func(e model.Event) bool {
		return e.Kind != model.EventIncidentOpened && e.Kind != model.EventIncidentClosed
	}, 30)
	in.Events = out.Before
	out.Trigger = analyze.IncidentTrigger(in)
	if r, ok := analyze.GroupRecurrence(a.view.Incidents(), culprit, now); ok {
		out.Recurrence = &r
	}
	end := inc.EndedAt
	if end.IsZero() {
		end = now
	}
	out.During = a.eventsBetween(ctx, inc.StartedAt, end.Add(impactAfter), func(e model.Event) bool {
		return analyze.ImpactEvent(e) && (culprit == "" || e.GroupKey != culprit)
	}, 20)
	out.Sites = []model.SiteImpact{}
	for _, app := range apps {
		if len(app.Domains) == 0 || app.ID == out.App {
			continue
		}
		if errs, usual, ok := analyze.SiteErrors(inc.StartedAt, end, a.appTraffic(app, now)); ok {
			out.Sites = append(out.Sites, model.SiteImpact{AppID: app.ID, App: app.Name, Errors5xx: errs, UsualErrors5xx: usual})
		}
	}
	sort.Slice(out.Sites, func(i, j int) bool { return out.Sites[i].Errors5xx > out.Sites[j].Errors5xx })
	if len(out.Sites) > maxImpactSites {
		out.Sites = out.Sites[:maxImpactSites]
	}
	return out
}

func (a *agent) analysisHandlers(h map[string]ipc.Handler) {
	h[ipc.MethodAppAnalysis] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p struct {
			ID string `json:"id"`
		}
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.appAnalysis(ctx, p.ID)
	}
	h[ipc.MethodServiceErrors] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p struct {
			ID string `json:"id"`
		}
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.serviceErrors(ctx, p.ID)
	}
}

type cachedUnitErrors struct {
	at  time.Time
	out model.ServiceErrors
}

func (a *agent) serviceErrors(ctx context.Context, unit string) (model.ServiceErrors, error) {
	known := false
	for _, u := range a.view.Inventory().Units {
		if u.Name == unit {
			known = true
			break
		}
	}
	if !known || !checks.ValidUnit(unit) {
		return model.ServiceErrors{}, ipc.ErrNotFound
	}
	cached := func() (model.ServiceErrors, bool) {
		a.unitErrMu.Lock()
		defer a.unitErrMu.Unlock()
		c, ok := a.unitErrCache[unit]
		return c.out, ok && time.Since(c.at) < analysisCacheFor
	}
	if out, ok := cached(); ok {
		return out, nil
	}
	a.unitErrRun.Lock()
	defer a.unitErrRun.Unlock()
	if out, ok := cached(); ok {
		return out, nil
	}
	groups, ok := checks.ServiceErrors(ctx, a.post.runner, unit)
	out := model.ServiceErrors{Unit: unit, Known: ok, Groups: groups}
	if out.Groups == nil {
		out.Groups = []model.LogErrorGroup{}
	}
	a.unitErrMu.Lock()
	if a.unitErrCache == nil || len(a.unitErrCache) >= maxCachedAnalyses {
		a.unitErrCache = map[string]cachedUnitErrors{}
	}
	a.unitErrCache[unit] = cachedUnitErrors{at: time.Now(), out: out}
	a.unitErrMu.Unlock()
	return out, nil
}
