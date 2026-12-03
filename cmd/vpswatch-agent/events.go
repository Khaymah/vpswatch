package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/alert"
	"github.com/Khaymah/vpswatch/internal/files"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/watch"
)

const (
	auditFirst     = 2 * time.Minute
	growthLookback = 7 * 24 * time.Hour
)

func (a *agent) emit(e model.Event) {
	if a.store != nil {
		id, err := a.store.InsertEvent(context.Background(), e)
		if err != nil {
			slog.Warn("persist event", "kind", e.Kind, "err", err)
		}
		e.ID = id
	}
	a.view.AddEvent(e)
	if a.notifier != nil {
		a.notifier.Notify(e)
	}
}

func (a *agent) setupAlerts() {
	t := a.cfg.Alerts.Telegram
	if !t.Enabled {
		return
	}
	tg, err := alert.NewTelegram(t.APIURL, t.CredentialFile, t.ChatID)
	if err != nil {
		slog.Error("telegram alerts disabled", "err", err)
		return
	}
	host, _ := os.Hostname()
	a.notifier = alert.NewNotifier(tg, &alert.Limiter{Cooldown: a.cfg.Alerts.Cooldown, MaxPerHour: a.cfg.Alerts.MaxPerHour}, a.cfg.Alerts.MinSeverity, host)
}

func findingSeverity(v model.Verdict) string {
	switch v {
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
			a.emit(model.Event{At: now, Kind: model.EventFindingOpened, Severity: findingSeverity(f.Verdict), GroupKey: f.GroupKey, Detail: fmt.Sprintf("%s (%s): %s", f.Rule, f.Verdict, f.Evidence)})
		}
	}
	for k, f := range prev {
		if _, ok := cur[k]; !ok {
			a.emit(model.Event{At: now, Kind: model.EventFindingResolved, Severity: model.SeverityInfo, GroupKey: f.GroupKey, Detail: f.Rule + " no longer applies"})
		}
	}
}

func (a *agent) diffUnits(now time.Time, units []model.Unit) {
	cur := map[string]string{}
	for _, u := range units {
		cur[u.Name] = u.ActiveState
	}
	a.mu.Lock()
	prev := a.unitStates
	a.unitStates = cur
	a.mu.Unlock()
	if prev == nil {
		return
	}
	for name, st := range cur {
		if st == "failed" && prev[name] != "failed" {
			a.emit(model.Event{At: now, Kind: model.EventUnitFailed, Severity: model.SeverityCritical, GroupKey: name, Detail: "unit entered failed state"})
		}
	}
}

func (a *agent) runFileAudit(ctx context.Context) {
	limits := files.DefaultLimits()
	limits.MaxEntries = a.cfg.Files.MaxEntries
	fsys := files.DirFS(a.cfg.Agent.ProcRoot)
	auditor := files.Auditor{FS: fsys, Limits: limits}
	every(ctx, auditFirst, a.cfg.Files.AuditEvery, func(now time.Time) {
		snap, inv := a.view.Snapshot(), a.view.Inventory()
		owners := files.Owners(fsys, snap.Groups, inv.Units, inv.Vhosts)
		actx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		defer cancel()
		audit := auditor.Run(actx, owners, snap.Groups, now)
		if a.store != nil {
			if old, err := a.store.PathSizesSince(ctx, now.Add(-growthLookback)); err == nil {
				files.ApplyGrowth(audit.Paths, old)
			} else {
				slog.Warn("path size history", "err", err)
			}
			if err := a.store.SavePathSizes(ctx, now, audit.Paths); err != nil {
				slog.Warn("save path sizes", "err", err)
			}
		}
		a.view.SetFileAudit(audit)
		slog.Info("file audit done", "paths", len(audit.Paths), "waste", len(audit.Waste), "reclaimable_bytes", audit.ReclaimableBytes, "duration_ms", audit.Duration.Milliseconds())
	})
}

func (a *agent) runWatch(ctx context.Context) {
	if len(a.cfg.Files.WatchPaths) == 0 {
		return
	}
	w := watch.Watcher{Root: a.cfg.Agent.ProcRoot, Paths: a.cfg.Files.WatchPaths, Debounce: a.cfg.Files.WatchDebounce, MaxWatches: a.cfg.Files.MaxWatches}
	err := w.Run(ctx, func(cs []watch.Change) {
		for _, c := range cs {
			a.emit(model.Event{At: c.At, Kind: model.EventFileChanged, Severity: model.SeverityInfo, Path: c.Path, Detail: strings.Join(c.Ops, ", ")})
		}
	})
	if err != nil {
		slog.Warn("file change watch stopped", "err", err)
	}
}
