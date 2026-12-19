package main

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/inventory"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/redact"
)

const (
	inventoryEvery = 5 * time.Minute
	evaluateEvery  = 5 * time.Minute
	statsWindow    = 24 * time.Hour
)

func redactLine(s string) string { return strings.Join(redact.Cmdline(strings.Fields(s)), " ") }

func (a *agent) runInventory(ctx context.Context) {
	c := inventory.Collector{FS: inventory.DirFS(a.cfg.Agent.ProcRoot), Runner: inventory.ExecRunner{}, Redact: redactLine, NginxConfDirs: a.layout.NginxConfDirs}
	every(ctx, 15*time.Second, inventoryEvery, func(now time.Time) {
		cctx, cancel := context.WithTimeout(ctx, time.Minute)
		defer cancel()
		inv := c.Collect(cctx, now)
		for _, e := range inv.Errors {
			slog.Debug("inventory partial", "err", e)
		}
		a.grouper.SetAliases(inventory.PM2Aliases(inv.PM2))
		a.restarts.Observe(now, inv.Units)
		a.diffUnits(now, inv.Units)
		a.view.SetInventory(inv)
	})
}

const pm2Every = 30 * time.Second

func (a *agent) runPM2Aliases(ctx context.Context) {
	fsys := inventory.DirFS(a.cfg.Agent.ProcRoot)
	every(ctx, 5*time.Second, pm2Every, func(time.Time) {
		a.grouper.SetAliases(inventory.PM2Aliases(inventory.PM2(fsys)))
	})
}

func (a *agent) runEvaluate(ctx context.Context) {
	every(ctx, 30*time.Second, evaluateEvery, func(now time.Time) { a.evaluate(ctx, now) })
}

func every(ctx context.Context, first, period time.Duration, fn func(time.Time)) {
	timer := time.NewTimer(first)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-timer.C:
			fn(now)
			timer.Reset(period)
		}
	}
}

func (a *agent) evaluate(ctx context.Context, now time.Time) {
	snap := a.view.Snapshot()
	inv := a.view.Inventory()
	units := map[string]model.Unit{}
	for _, u := range inv.Units {
		units[u.Name] = u
	}
	stats := map[string]analyze.GroupStats{}
	var findings []model.Finding
	running := map[string]bool{}
	synced := map[string]bool{}
	judge := func(g model.Group, st analyze.GroupStats) {
		synced[g.Key] = true
		in := analyze.RuleInput{Group: g, Stats: st, CPUCount: snap.Host.CPUCount, HostMemTotalBytes: snap.Host.Mem.TotalBytes, HostMemPressurePct: snap.Host.Pressure.Memory.SomeAvg60Pct, Now: now}
		if u, ok := units[g.Unit]; ok {
			in.Unit, in.RestartsInWindow = &u, a.restarts.InWindow(u.Name)
		}
		fs := analyze.Evaluate(in)
		if a.store != nil {
			if err := a.store.SyncFindings(ctx, g.Key, fs, now); err != nil {
				slog.Warn("sync findings", "group_key", g.Key, "err", err)
			}
		}
		findings = append(findings, fs...)
	}
	for _, g := range snap.Groups {
		if g.Kind == model.KindKernel {
			continue
		}
		running[g.Unit] = true
		var st analyze.GroupStats
		if a.store != nil {
			pts, _, err := a.store.GroupSeries(ctx, g.Key, now.Add(-statsWindow), now)
			if err != nil {
				slog.Warn("group series", "group_key", g.Key, "err", err)
				continue
			}
			if len(pts) > 0 {
				st = analyze.Stats(pts)
				stats[g.Key] = st
			}
		}
		judge(g, st)
	}
	for _, u := range inv.Units {
		if !running[u.Name] && (u.ActiveState == "failed" || u.SubState == "auto-restart") {
			judge(model.Group{Key: u.Name, Unit: u.Name}, analyze.GroupStats{})
		}
	}
	for key, fs := range analyze.DiskFindings(snap.Host.Disks, now) {
		synced[key] = true
		if a.store != nil {
			if err := a.store.SyncFindings(ctx, key, fs, now); err != nil {
				slog.Warn("sync findings", "group_key", key, "err", err)
			}
		}
		findings = append(findings, fs...)
	}
	if a.store != nil {
		if open, err := a.store.Findings(ctx, false); err == nil {
			findings = a.resolveUnseen(ctx, open, synced, now)
		}
	}
	var trend []model.HostPoint
	if a.store != nil {
		if pts, _, err := a.store.HostSeries(ctx, now.Add(-diskTrendFor), now); err == nil {
			trend = pts
		}
	}
	a.mu.Lock()
	a.groupStats, a.diskTrend = stats, trend
	a.mu.Unlock()
	a.diffFindings(now, findings)
	a.view.SetServices(analyze.Services(analyze.ServicesInput{Groups: snap.Groups, Stats: stats, Inventory: inv, Findings: findings, Now: now}), findings)
	a.evaluated.Store(true)
}

const unseenGrace = 15 * time.Minute

func (a *agent) resolveUnseen(ctx context.Context, open []model.Finding, synced map[string]bool, now time.Time) []model.Finding {
	kept := open[:0]
	gone := map[string]bool{}
	for _, f := range open {
		if synced[f.GroupKey] || now.Sub(f.LastSeen) < unseenGrace {
			kept = append(kept, f)
			continue
		}
		if !gone[f.GroupKey] {
			gone[f.GroupKey] = true
			if err := a.store.SyncFindings(ctx, f.GroupKey, nil, now); err != nil {
				slog.Warn("resolve findings", "group_key", f.GroupKey, "err", err)
			}
		}
	}
	return kept
}
