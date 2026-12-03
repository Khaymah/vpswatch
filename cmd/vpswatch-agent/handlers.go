package main

import (
	"context"
	"encoding/json"
	"os"
	"os/user"
	"time"

	"github.com/Khaymah/vpswatch/internal/ipc"
)

var lookupGroup = user.LookupGroup

type idParams struct {
	ID int64 `json:"id"`
}

type sinceParams struct {
	Since time.Time `json:"since"`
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
}

func decode(raw json.RawMessage, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func (a *agent) handlers() map[string]ipc.Handler {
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
		ipc.MethodIncidentGet: func(_ context.Context, raw json.RawMessage) (any, error) {
			var p idParams
			if err := decode(raw, &p); err != nil {
				return nil, err
			}
			inc, ok := a.view.Incident(p.ID)
			if !ok {
				return nil, ipc.ErrNotFound
			}
			return inc, nil
		},
		ipc.MethodAgentStatus: func(context.Context, json.RawMessage) (any, error) {
			return a.status(), nil
		},
	}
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
	}
	self := int32(os.Getpid())
	for _, p := range snap.Procs {
		if p.Key.PID == self {
			st.RSSBytes, st.CPUPct = p.RSSBytes, p.CPUPct
		}
	}
	return st
}
