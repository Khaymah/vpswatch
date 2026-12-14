package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"time"

	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/store"
)

const (
	trafficSaveEvery = time.Hour
	maxReportDays    = 90
)

func (a *agent) saveTrafficDays(ctx context.Context, now time.Time) {
	if a.store == nil {
		return
	}
	var rows []store.TrafficDay
	for _, p := range a.accessLogs() {
		byDay := map[int64]*store.TrafficDay{}
		for _, h := range a.tailer.Hourly(p, now) {
			day := h.At.Unix() / 86400
			d, ok := byDay[day]
			if !ok {
				d = &store.TrafficDay{Day: time.Unix(day*86400, 0), LogPath: p}
				byDay[day] = d
			}
			d.Requests, d.Bots, d.Errors5xx = d.Requests+h.Requests, d.Bots+h.Bots, d.Errors5xx+h.Errors5xx
		}
		for _, d := range byDay {
			rows = append(rows, *d)
		}
	}
	if err := a.store.SaveTrafficDays(ctx, rows); err != nil {
		slog.Warn("save daily traffic", "err", err)
	}
	if err := a.store.PruneTrafficDays(ctx, now.Add(-a.cfg.Store.HourRetention)); err != nil {
		slog.Warn("prune daily traffic", "err", err)
	}
}

func (a *agent) runTrafficDays(ctx context.Context) {
	every(ctx, 5*time.Minute, trafficSaveEvery, func(now time.Time) { a.saveTrafficDays(ctx, now) })
}

func (a *agent) report(ctx context.Context, days int) model.Report {
	if days < 1 || days > maxReportDays {
		days = 30
	}
	now := time.Now()
	from := now.Add(-time.Duration(days) * 24 * time.Hour)
	host, _ := os.Hostname()
	in := analyze.ReportInput{Now: now, Days: days, Host: host, Apps: a.view.Apps(), Audit: a.view.FileAudit(), Overview: a.view.Overview(),
		Averages: map[string]analyze.AppAverage{}, Traffic: map[string]int{}, Projects: map[string]string{}, Events: map[string]int{}}
	for _, p := range a.conf().Projects {
		for _, id := range p.Apps {
			in.Projects[id] = p.Name
		}
	}
	if a.store != nil {
		if avg, err := a.store.GroupAverages(ctx, from, now); err == nil {
			for k, v := range avg {
				in.Averages[k] = analyze.AppAverage{AvgCPUPct: v.AvgCPUPct, AvgAnonBytes: v.AvgAnonBytes, Samples: v.Samples}
			}
		} else {
			slog.Warn("report averages", "err", err)
		}
		if counts, err := a.store.EventCounts(ctx, from, now); err == nil {
			in.Events = counts
		}
		a.saveTrafficDays(ctx, now)
		if totals, err := a.store.TrafficTotals(ctx, from, now); err == nil {
			for _, v := range a.view.Inventory().Vhosts {
				if t, ok := totals[v.AccessLog]; ok && v.AccessLog != "" {
					in.Traffic[v.File] += t.Requests - t.Bots
				}
			}
		}
	}
	return analyze.Report(in)
}

func (a *agent) reportHandlers(h map[string]ipc.Handler) {
	h[ipc.MethodReportGet] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p struct {
			Days int `json:"days"`
		}
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return a.report(ctx, p.Days), nil
	}
	h[ipc.MethodReportCSV] = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p struct {
			Days int `json:"days"`
		}
		if err := decode(raw, &p); err != nil {
			return nil, ipc.Invalid(err)
		}
		return analyze.ReportCSV(a.report(ctx, p.Days)), nil
	}
}
