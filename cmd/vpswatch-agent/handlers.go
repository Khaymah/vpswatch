package main

import (
	"context"
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/redact"
	"github.com/Khaymah/vpswatch/internal/store"
	"github.com/Khaymah/vpswatch/internal/update"
)

var lookupGroup = user.LookupGroup

type idParams struct {
	ID int64 `json:"id"`
}

type sinceParams struct {
	Since time.Time `json:"since"`
}

type eventsParams struct {
	Since time.Time `json:"since"`
	Limit int       `json:"limit"`
}

type rangeParams struct {
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	GroupKey string    `json:"group_key,omitempty"`
}

type hostSeries struct {
	ResolutionSec int               `json:"resolution_s"`
	Points        []model.HostPoint `json:"points"`
}

type groupSeries struct {
	GroupKey      string             `json:"group_key"`
	ResolutionSec int                `json:"resolution_s"`
	Points        []model.GroupPoint `json:"points"`
}

type agentStatus struct {
	Version     string        `json:"version"`
	StartedAt   time.Time     `json:"started_at"`
	PID         int           `json:"pid"`
	RSSBytes    uint64        `json:"rss_bytes"`
	CPUPct      float64       `json:"cpu_pct"`
	HasCgroupV2 bool          `json:"has_cgroup_v2"`
	ProcCount   int           `json:"proc_count"`
	GroupCount  int           `json:"group_count"`
	Interval    time.Duration `json:"interval_ns"`
	Baseline    float64       `json:"baseline_cpu_pct"`
	HasStore    bool          `json:"has_store"`
	Hostname    string        `json:"hostname"`
	OSName      string        `json:"os_name"`
	Kernel      string        `json:"kernel"`
	BootTime    time.Time     `json:"boot_time"`
	Panel       string        `json:"panel"`
	Update      *update.State `json:"update,omitempty"`
}

func decode(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func (a *agent) handlers() map[string]ipc.Handler {
	h := a.readHandlers()
	a.settingsHandlers(h)
	a.analysisHandlers(h)
	a.postureHandlers(h)
	a.reportHandlers(h)
	a.explainHandlers(h)
	a.chatHandlers(h)
	a.actionsHandlers(h)
	return h
}

func (a *agent) readHandlers() map[string]ipc.Handler {
	return map[string]ipc.Handler{
		ipc.MethodSnapshotGet: func(context.Context, json.RawMessage) (any, error) {
			return a.view.Snapshot(), nil
		},
		ipc.MethodMemoryGet: func(context.Context, json.RawMessage) (any, error) {
			return a.view.Memory(), nil
		},
		ipc.MethodHistoryGet: func(_ context.Context, raw json.RawMessage) (any, error) {
			var p sinceParams
			if err := decode(raw, &p); err != nil {
				return nil, err
			}
			return a.view.History(p.Since), nil
		},
		ipc.MethodIncidentsList: func(context.Context, json.RawMessage) (any, error) {
			list := a.view.Incidents()
			for i := range list {
				list[i].NewProcs = nil
			}
			return list, nil
		},
		ipc.MethodIncidentGet: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var p idParams
			if err := decode(raw, &p); err != nil {
				return nil, err
			}
			inc, ok := a.view.Incident(p.ID)
			if !ok {
				return nil, ipc.ErrNotFound
			}
			return a.incidentView(ctx, inc), nil
		},
		ipc.MethodAgentStatus: func(context.Context, json.RawMessage) (any, error) {
			return a.status(), nil
		},
		ipc.MethodServicesList: func(context.Context, json.RawMessage) (any, error) {
			return a.view.Services(), nil
		},
		ipc.MethodFindingsList: func(context.Context, json.RawMessage) (any, error) {
			return a.view.Findings(), nil
		},
		ipc.MethodInventoryGet: func(context.Context, json.RawMessage) (any, error) {
			return a.view.Inventory(), nil
		},
		ipc.MethodFilesAudit: func(context.Context, json.RawMessage) (any, error) {
			return a.view.FileAudit(), nil
		},
		ipc.MethodEventsList: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var p eventsParams
			if err := decode(raw, &p); err != nil {
				return nil, err
			}
			return a.events(ctx, p)
		},
		ipc.MethodAppsList: func(context.Context, json.RawMessage) (any, error) {
			return a.view.Apps(), nil
		},
		ipc.MethodAppGet: func(_ context.Context, raw json.RawMessage) (any, error) {
			var p struct {
				ID string `json:"id"`
			}
			if err := decode(raw, &p); err != nil {
				return nil, err
			}
			app, ok := a.view.App(p.ID)
			if !ok {
				return nil, ipc.ErrNotFound
			}
			return app, nil
		},
		ipc.MethodOverviewGet: func(context.Context, json.RawMessage) (any, error) {
			o := a.view.Overview()
			if o.Insights == nil {
				o.Insights = []model.Insight{}
			}
			return o, nil
		},
		ipc.MethodSettingsGet: func(context.Context, json.RawMessage) (any, error) {
			return a.settingsView(), nil
		},
		ipc.MethodConfigGet: func(context.Context, json.RawMessage) (any, error) {
			return publicConfig(a.conf()), nil
		},
		ipc.MethodHistoryRange: func(ctx context.Context, raw json.RawMessage) (any, error) {
			p, err := decodeRange(raw)
			if err != nil {
				return nil, err
			}
			return a.hostRange(ctx, p)
		},
		ipc.MethodGroupHistory: func(ctx context.Context, raw json.RawMessage) (any, error) {
			p, err := decodeRange(raw)
			if err != nil {
				return nil, err
			}
			if a.store == nil {
				return groupSeries{GroupKey: p.GroupKey}, nil
			}
			pts, res, err := a.store.GroupSeries(ctx, p.GroupKey, p.From, p.To)
			if err != nil {
				return nil, err
			}
			return groupSeries{GroupKey: p.GroupKey, ResolutionSec: res, Points: pts}, nil
		},
	}
}

func (a *agent) events(ctx context.Context, p eventsParams) ([]model.Event, error) {
	if p.Limit <= 0 || p.Limit > 500 {
		p.Limit = 200
	}
	if p.Since.IsZero() {
		p.Since = time.Now().Add(-7 * 24 * time.Hour)
	}
	if a.store == nil {
		return a.view.Events(p.Since, p.Limit), nil
	}
	list, err := a.store.Events(ctx, p.Since, p.Limit)
	if list == nil && err == nil {
		list = []model.Event{}
	}
	return list, err
}

func publicConfig(c config.Config) config.Config {
	if c.Alerts.Telegram.ChatID != "" {
		c.Alerts.Telegram.ChatID = redact.Mask
	}
	c.Files.WatchPaths = append([]string(nil), c.Files.WatchPaths...)
	c.Alerts.Channels = append([]config.Channel(nil), c.Alerts.Channels...)
	for n := range c.Alerts.Channels {
		if c.Alerts.Channels[n].ChatID != "" {
			c.Alerts.Channels[n].ChatID = redact.Mask
		}
	}
	return c
}

func decodeRange(raw json.RawMessage) (rangeParams, error) {
	var p rangeParams
	if err := decode(raw, &p); err != nil {
		return p, err
	}
	if p.To.IsZero() {
		p.To = time.Now()
	}
	if p.From.IsZero() || !p.From.Before(p.To) {
		p.From = p.To.Add(-time.Hour)
	}
	return p, nil
}

func (a *agent) hostRange(ctx context.Context, p rangeParams) (hostSeries, error) {
	if a.store == nil || store.ResolutionFor(p.To.Sub(p.From)) == store.ResRaw {
		pts := a.view.History(p.From)
		for len(pts) > 0 && pts[len(pts)-1].At.After(p.To) {
			pts = pts[:len(pts)-1]
		}
		return hostSeries{ResolutionSec: store.ResRaw, Points: pts}, nil
	}
	pts, res, err := a.store.HostSeries(ctx, p.From, p.To)
	if err != nil {
		return hostSeries{}, err
	}
	return hostSeries{ResolutionSec: res, Points: pts}, nil
}

func (a *agent) status() agentStatus {
	snap := a.view.Snapshot()
	st := agentStatus{
		Version:     version,
		StartedAt:   a.startedAt,
		PID:         os.Getpid(),
		HasCgroupV2: a.collector.HasCgroupV2(),
		ProcCount:   len(snap.Procs),
		GroupCount:  len(snap.Groups),
		Interval:    snap.Interval,
		Baseline:    a.detector.Baseline(),
		HasStore:    a.store != nil,
		BootTime:    snap.Host.BootTime,
		Panel:       a.layout.Panel,
	}
	st.Hostname, st.OSName, st.Kernel = a.identity()
	if a.cfg.Agent.StateDir != "" {
		if u, ok := update.ReadState(filepath.Join(a.cfg.Agent.StateDir, "update.json")); ok {
			st.Update = &u
		}
	}
	self := int32(os.Getpid())
	for _, p := range snap.Procs {
		if p.Key.PID == self {
			st.RSSBytes, st.CPUPct = p.RSSBytes, p.CPUPct
		}
	}
	return st
}
