package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/classify"
	"github.com/Khaymah/vpswatch/internal/collect"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/live"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/redact"
)

type agent struct {
	cfg       config.Config
	startedAt time.Time
	collector *collect.Collector
	grouper   *classify.Grouper
	detector  *analyze.Detector
	view      *live.View

	mu        sync.Mutex
	nextID    int64
	currentID int64
}

func newAgent(cfg config.Config) (*agent, error) {
	sigs, err := classify.LoadSignatures(cfg.Agent.SignaturesPath)
	if errors.Is(err, fs.ErrNotExist) {
		sigs, err = classify.DefaultSignatures(), nil
	}
	if err != nil {
		return nil, err
	}
	src := collect.NewDirSource(cfg.Agent.ProcRoot)
	c := collect.New(src, collect.Options{SlowEvery: cfg.Agent.SlowInterval, CmdlineFilter: redact.Cmdline})
	if !c.HasCgroupV2() {
		slog.Warn("cgroup v2 not found, per-service cpu and memory fall back to process sums")
	}
	return &agent{
		cfg:       cfg,
		startedAt: time.Now(),
		collector: c,
		grouper:   classify.New(sigs),
		detector:  analyze.NewDetector(spikeConfig(cfg.Spike)),
		view:      live.New(cfg.Agent.HistoryPoints, cfg.Agent.MaxIncidents),
	}, nil
}

func spikeConfig(s config.Spike) analyze.SpikeConfig {
	sc := analyze.DefaultSpikeConfig()
	sc.ThresholdPct, sc.MinPct, sc.DeltaPct, sc.HysteresisPct = s.ThresholdPct, s.MinPct, s.DeltaPct, s.HysteresisPct
	sc.Sustain, sc.Recover = s.Sustain, s.Recover
	return sc
}

func (a *agent) observe(snap model.Snapshot) {
	snap.Groups = a.grouper.Group(snap.Procs, snap.Cgroups)
	mem := analyze.MemoryReport(snap.At, snap.Host.Mem, snap.Groups)
	inc, change := a.detector.Observe(snap)
	if change != analyze.ChangeNone {
		a.recordIncident(inc, change)
	}
	a.view.SetSnapshot(snap, mem)
}

func (a *agent) recordIncident(inc model.Incident, change analyze.Change) {
	a.mu.Lock()
	if change == analyze.ChangeOpened {
		a.nextID++
		a.currentID = a.nextID
	}
	inc.ID = a.currentID
	a.mu.Unlock()
	a.view.UpsertIncident(inc)
	switch change {
	case analyze.ChangeOpened:
		slog.Info("incident opened", "incident_id", inc.ID, "cause", inc.Cause, "culprit", topCulprit(inc))
	case analyze.ChangeClosed:
		slog.Info("incident closed", "incident_id", inc.ID, "peak_cpu_pct", inc.PeakCPUPct, "culprit", topCulprit(inc), "duration_ms", inc.EndedAt.Sub(inc.StartedAt).Milliseconds())
	}
}

func topCulprit(inc model.Incident) string {
	if len(inc.Culprits) == 0 {
		return ""
	}
	return inc.Culprits[0].GroupKey
}

func run(ctx context.Context, cfg config.Config) error {
	a, err := newAgent(cfg)
	if err != nil {
		return err
	}
	ln, err := ipc.ListenUnix(cfg.Agent.SocketPath, 0o660, socketGroup(cfg.Agent.SocketGroup))
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(cfg.Agent.SocketPath) }()
	slog.Info("agent started", "socket_path", cfg.Agent.SocketPath, "proc_root", cfg.Agent.ProcRoot, "fast_interval", cfg.Agent.FastInterval)

	go a.collector.Run(ctx, cfg.Agent.FastInterval, a.observe)
	if err := ipc.NewServer(a.handlers()).Serve(ctx, ln); err != nil {
		return fmt.Errorf("agent: %w", err)
	}
	return nil
}

func socketGroup(name string) string {
	if name == "" {
		return ""
	}
	if _, err := lookupGroup(name); err != nil {
		slog.Warn("socket group missing, keeping default group", "group", name)
		return ""
	}
	return name
}
