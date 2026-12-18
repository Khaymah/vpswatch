package main

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/files"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/watch"
)

const (
	auditFirst       = 2 * time.Minute
	eventQueue       = 1024
	eventBatch       = 256
	watchDetailLimit = 20
	watchRetry       = 10 * time.Minute
	day              = 24 * time.Hour
)

var notifiable = map[string]bool{model.EventIncidentOpened: true, model.EventAgentUpdated: true, model.EventProcessKilled: true, model.EventAccountAdded: true, model.EventActionRun: true}

func (a *agent) emit(e model.Event) {
	if a.eventCh == nil {
		a.record([]model.Event{e})
		return
	}
	select {
	case a.eventCh <- e:
	default:
		slog.Warn("event queue full, dropping event", "kind", e.Kind)
	}
}

func (a *agent) record(batch []model.Event) {
	if a.store != nil {
		if err := a.store.InsertEvents(context.Background(), batch); err != nil {
			slog.Warn("persist events", "count", len(batch), "err", err)
		}
	}
	for _, e := range batch {
		if e.ID == 0 {
			e.ID = -a.localEventID.Add(1)
		}
		a.view.AddEvent(e)
		if a.dispatch != nil && notifiable[e.Kind] {
			a.dispatch.Event(e)
		}
	}
}

func (a *agent) runEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-a.eventCh:
			batch := []model.Event{e}
		drain:
			for len(batch) < eventBatch {
				select {
				case next := <-a.eventCh:
					batch = append(batch, next)
				default:
					break drain
				}
			}
			a.record(batch)
		}
	}
}

func findingSeverity(f model.Finding) string {
	if f.Rule == analyze.RuleDiskCritical {
		return model.SeverityCritical
	}
	switch f.Verdict {
	case model.VerdictLeaking, model.VerdictUnstable, model.VerdictStarved:
		return model.SeverityWarning
	}
	return model.SeverityInfo
}

func findingKey(f model.Finding) string { return f.GroupKey + "|" + f.Rule }

func (a *agent) diffFindings(now time.Time, open []model.Finding) {
	cur := map[string]model.Finding{}
	for _, f := range open {
		cur[findingKey(f)] = f
	}
	a.mu.Lock()
	prev, seeded := a.openFindings, a.findingsSeeded
	a.openFindings, a.findingsSeeded = cur, true
	a.mu.Unlock()
	if !seeded {
		return
	}
	for k, f := range cur {
		if _, ok := prev[k]; !ok {
			a.emit(model.Event{At: now, Kind: model.EventFindingOpened, Severity: findingSeverity(f), GroupKey: f.GroupKey, Detail: fmt.Sprintf("%s (%s): %s", f.Rule, f.Verdict, f.Evidence.EN), Text: analyze.FindingText(f, false)})
		}
	}
	for k, f := range prev {
		if _, ok := cur[k]; !ok {
			a.emit(model.Event{At: now, Kind: model.EventFindingResolved, Severity: model.SeverityInfo, GroupKey: f.GroupKey, Detail: f.Rule + " no longer applies", Text: analyze.FindingText(f, true)})
		}
	}
}

func (a *agent) diffUnits(now time.Time, units []model.Unit) {
	cur := map[string]string{}
	for _, u := range units {
		cur[u.Name] = u.ActiveState
	}
	if len(units) == 0 {
		return
	}
	a.mu.Lock()
	prev := a.unitStates
	for name, st := range prev {
		if _, ok := cur[name]; !ok {
			cur[name] = st
		}
	}
	a.unitStates = cur
	a.mu.Unlock()
	if prev == nil {
		return
	}
	for name, st := range cur {
		if st == "failed" && prev[name] != "failed" {
			a.emit(model.Event{At: now, Kind: model.EventUnitFailed, Severity: model.SeverityCritical, GroupKey: name, Detail: "unit entered failed state",
				Text: model.Text{AR: "فشلت الخدمة " + name, EN: "The service " + name + " failed"}})
		}
	}
}

func (a *agent) runFileAudit(ctx context.Context) {
	limits := files.DefaultLimits()
	limits.MaxEntries = a.cfg.Files.MaxEntries
	limits.TotalEntries = a.cfg.Files.TotalEntries
	limits.CPUShare = a.cfg.Files.AuditCPUPct / 100
	fsys := files.DirFS(a.cfg.Agent.ProcRoot)
	auditor := files.Auditor{FS: fsys, Limits: limits}
	every(ctx, auditFirst, a.cfg.Files.AuditEvery, func(now time.Time) {
		snap, inv := a.view.Snapshot(), a.view.Inventory()
		owners := files.Owners(fsys, snap.Groups, inv.Units, inv.Vhosts, a.layout.FileRoots)
		slog.Info("file audit started", "roots", len(owners), "cpu_share_pct", a.cfg.Files.AuditCPUPct, "total_entries", limits.TotalEntries)
		actx, cancel := context.WithTimeout(ctx, 3*time.Hour)
		defer cancel()
		audit := auditor.Run(actx, owners, snap.Groups, now)
		audit.Databases = files.Databases(actx, fsys)
		audit.SlowQueries = files.SlowQueries(fsys, now, audit.Databases)
		audit.PGSlowQueries = files.PGSlowQueries(fsys, now, audit.Databases)
		if a.store != nil {
			if old, err := a.store.PathSizesBetween(ctx, now.Add(-8*day), now.Add(-6*day)); err == nil {
				files.ApplyGrowth(audit.Paths, old)
				files.ApplyDatabaseGrowth(audit.Databases, old)
			} else {
				slog.Warn("path size history", "err", err)
			}
			sizes := append([]model.PathUsage{}, audit.Paths...)
			for _, d := range audit.Databases {
				sizes = append(sizes, model.PathUsage{Path: d.Path, Bytes: d.Bytes})
			}
			if err := a.store.SavePathSizes(ctx, now, sizes); err != nil {
				slog.Warn("save path sizes", "err", err)
			}
		}
		a.view.SetFileAudit(audit)
		slog.Info("file audit done", "paths", len(audit.Paths), "waste", len(audit.Waste), "reclaimable_bytes", audit.ReclaimableBytes, "duration_ms", audit.Duration.Milliseconds(), "errors", len(audit.Errors))
	})
}

func (a *agent) runWatch(ctx context.Context) {
	if len(a.layout.WatchPaths) == 0 {
		return
	}
	w := watch.Watcher{Root: a.cfg.Agent.ProcRoot, Paths: a.layout.WatchPaths, Debounce: a.cfg.Files.WatchDebounce, MaxWatches: a.cfg.Files.MaxWatches}
	for {
		err := w.Run(ctx, func(cs []watch.Change) {
			for _, e := range changeEvents(cs, a.layout.WatchPaths) {
				a.emit(e)
			}
		})
		if err == nil || ctx.Err() != nil {
			return
		}
		slog.Warn("file change watch stopped, retrying later", "err", err, "retry_in", watchRetry)
		select {
		case <-ctx.Done():
			return
		case <-time.After(watchRetry):
		}
	}
}

func changeEvents(cs []watch.Change, roots []string) []model.Event {
	if len(cs) <= watchDetailLimit {
		out := make([]model.Event, 0, len(cs))
		for _, c := range cs {
			out = append(out, model.Event{At: c.At, Kind: model.EventFileChanged, Severity: model.SeverityInfo, Path: c.Path, Detail: strings.Join(c.Ops, ", "), Text: analyze.FileChangeText(c.Path, 1)})
		}
		return out
	}
	type agg struct {
		count int
		at    time.Time
		ops   map[string]bool
	}
	byRoot := map[string]*agg{}
	var order []string
	for _, c := range cs {
		r := rootOf(c.Path, roots)
		g, ok := byRoot[r]
		if !ok {
			g = &agg{ops: map[string]bool{}}
			byRoot[r] = g
			order = append(order, r)
		}
		g.count++
		if c.At.After(g.at) {
			g.at = c.At
		}
		for _, op := range c.Ops {
			g.ops[op] = true
		}
	}
	out := make([]model.Event, 0, len(order))
	for _, r := range order {
		g := byRoot[r]
		ops := make([]string, 0, len(g.ops))
		for op := range g.ops {
			ops = append(ops, op)
		}
		sort.Strings(ops)
		out = append(out, model.Event{At: g.at, Kind: model.EventFileChanged, Severity: model.SeverityInfo, Path: r, Detail: fmt.Sprintf("%d paths changed (%s)", g.count, strings.Join(ops, ", ")), Text: analyze.FileChangeText(r, g.count)})
	}
	return out
}

func rootOf(p string, roots []string) string {
	best := p
	bestLen := 0
	for _, r := range roots {
		if (p == r || strings.HasPrefix(p, strings.TrimSuffix(r, "/")+"/")) && len(r) > bestLen {
			best, bestLen = r, len(r)
		}
	}
	return best
}
