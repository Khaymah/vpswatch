package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Khaymah/vpswatch/internal/accesslog"
	"github.com/Khaymah/vpswatch/internal/alert"
	"github.com/Khaymah/vpswatch/internal/analyze"
	"github.com/Khaymah/vpswatch/internal/checks"
	"github.com/Khaymah/vpswatch/internal/classify"
	"github.com/Khaymah/vpswatch/internal/collect"
	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/inventory"
	"github.com/Khaymah/vpswatch/internal/ipc"
	"github.com/Khaymah/vpswatch/internal/live"
	"github.com/Khaymah/vpswatch/internal/model"
	"github.com/Khaymah/vpswatch/internal/redact"
	"github.com/Khaymah/vpswatch/internal/store"
)

const statusWindow = time.Minute

type agent struct {
	evaluated  atomic.Bool
	cfg        config.Config
	startedAt  time.Time
	collector  *collect.Collector
	grouper    *classify.Grouper
	detector   *analyze.Detector
	view       *live.View
	store      *store.Store
	writer     *store.Writer
	restarts   *analyze.RestartTracker
	dispatch   *alert.Dispatcher
	base       config.Config
	live       atomic.Pointer[config.Config]
	httpClient *http.Client

	pendingSpike atomic.Pointer[analyze.SpikeConfig]
	settingsMu   sync.Mutex
	settingsRev  atomic.Uint64

	analysisMu    sync.Mutex
	analysisCache map[string]cachedAnalysis
	unitErrMu     sync.Mutex
	unitErrRun    sync.Mutex
	unitErrCache  map[string]cachedUnitErrors
	layout        inventory.Layout
	tailer        *accesslog.Tailer
	eventCh       chan model.Event

	localEventID atomic.Int64

	mu          sync.Mutex
	nextID      int64
	currentID   int64
	lastPersist time.Time

	openFindings   map[string]model.Finding
	findingsSeeded bool
	unitStates     map[string]string
	groupStats     map[string]analyze.GroupStats
	diskTrend      []model.HostPoint
	watchSince     map[string]time.Time
	appRecords     map[string]model.AppRecord
	appMarks       map[string]appMark
	packagesAt     time.Time
	post           postureState
	explain        explainState
	chat           chatState
	actions        actionsState
}

func newAgent(cfg, base config.Config) (*agent, error) {
	sigs, err := classify.LoadSignatures(cfg.Agent.SignaturesPath)
	if errors.Is(err, fs.ErrNotExist) {
		sigs, err = classify.DefaultSignatures(), nil
	}
	if err != nil {
		return nil, err
	}
	src := collect.NewDirSource(cfg.Agent.ProcRoot)
	root := cfg.Agent.ProcRoot
	c := collect.New(src, collect.Options{SlowEvery: cfg.Agent.SlowInterval, CmdlineFilter: redact.Cmdline, StatFS: func(mount string) (collect.FSStats, error) {
		return collect.SysStatFS(filepath.Join(root, mount))
	}})
	if !c.HasCgroupV2() {
		slog.Warn("cgroup v2 not found, per-service cpu and memory fall back to process sums")
	}
	a := &agent{
		cfg:        cfg,
		base:       base,
		httpClient: alert.PublicClient(),
		startedAt:  time.Now(),
		collector:  c,
		grouper:    classify.New(sigs),
		detector:   analyze.NewDetector(spikeConfig(cfg.Spike)),
		view:       live.New(cfg.Agent.HistoryPoints, cfg.Agent.MaxIncidents),
		restarts:   analyze.NewRestartTracker(24 * time.Hour),
		eventCh:    make(chan model.Event, eventQueue),
		tailer:     accesslog.NewTailer(cfg.Agent.ProcRoot),
	}
	a.layout = inventory.DetectLayout(inventory.DirFS(cfg.Agent.ProcRoot), inventory.LayoutOverrides{
		Panel:         cfg.Inventory.Panel,
		NginxConfDirs: cfg.Inventory.NginxConfDirs,
		FileRoots:     cfg.Files.ExtraRoots,
		WatchPaths:    cfg.Files.WatchPaths,
	})
	if a.layout.Panel != inventory.PanelNone {
		slog.Info("hosting panel detected", "panel", a.layout.Panel, "nginx_conf_dirs", a.layout.NginxConfDirs, "file_roots", a.layout.FileRoots)
	}
	a.live.Store(&cfg)
	a.post.client, a.post.runner = checks.SiteClient(), inventory.ExecRunner{}
	a.openStore()
	a.dispatch = alert.NewDispatcher(a.stateFile(notifyStateFile), a.dispatchOptions(cfg, a.secrets()))
	return a, nil
}

func (a *agent) openStore() {
	if a.cfg.Store.Path == "" {
		return
	}
	st, err := store.Open(a.cfg.Store.Path)
	if err != nil {
		slog.Error("store unavailable, running without history", "path", a.cfg.Store.Path, "err", err)
		return
	}
	ctx := context.Background()
	if err := st.CloseDanglingIncidents(ctx); err != nil {
		slog.Warn("close dangling incidents", "err", err)
	}
	if list, err := st.Incidents(ctx, time.Now().Add(-a.cfg.Store.HourRetention), a.cfg.Agent.MaxIncidents); err == nil {
		a.view.SetIncidents(list)
	}
	opts := store.DefaultWriterOptions()
	opts.Retention = store.Retention{Raw: a.cfg.Store.RawRetention, Minute: a.cfg.Store.MinuteRetention, Hour: a.cfg.Store.HourRetention}
	a.store, a.writer = st, store.NewWriter(st, opts)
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
	snap.Status = analyze.HostStatus(snap.Host, a.view.History(snap.At.Add(-statusWindow)))
	if sc := a.pendingSpike.Swap(nil); sc != nil {
		a.detector.SetConfig(*sc)
	}
	inc, change := a.detector.Observe(snap)
	if change != analyze.ChangeNone {
		a.recordIncident(inc, change, snap.At)
	}
	a.view.SetSnapshot(snap, mem)
	if a.writer != nil {
		a.writer.Add(snap)
	}
}

func (a *agent) recordIncident(inc model.Incident, change analyze.Change, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case change == analyze.ChangeOpened && a.store != nil:
		id, err := a.store.InsertIncident(context.Background(), inc, now)
		if err != nil {
			slog.Error("persist incident", "err", err)
			a.nextID++
			id = -a.nextID
		}
		a.currentID, a.lastPersist = id, now
	case change == analyze.ChangeOpened:
		a.nextID++
		a.currentID = a.nextID
	}
	inc.ID = a.currentID
	defer a.incidentEvent(inc, change, now)
	if a.store != nil && inc.ID > 0 && change != analyze.ChangeOpened && (change == analyze.ChangeClosed || now.Sub(a.lastPersist) >= 10*time.Second) {
		if err := a.store.UpdateIncident(context.Background(), inc, now); err != nil {
			slog.Error("persist incident", "incident_id", inc.ID, "err", err)
		}
		a.lastPersist = now
	}
	a.view.UpsertIncident(inc)
	switch change {
	case analyze.ChangeOpened:
		slog.Info("incident opened", "incident_id", inc.ID, "cause", inc.Cause, "culprit", analyze.IncidentGroup(inc))
	case analyze.ChangeClosed:
		slog.Info("incident closed", "incident_id", inc.ID, "peak_cpu_pct", inc.PeakCPUPct, "culprit", analyze.IncidentGroup(inc), "duration_ms", inc.EndedAt.Sub(inc.StartedAt).Milliseconds())
	}
}

func (a *agent) incidentEvent(inc model.Incident, change analyze.Change, now time.Time) {
	switch change {
	case analyze.ChangeOpened:
		a.emit(model.Event{At: now, Kind: model.EventIncidentOpened, Severity: model.SeverityWarning, GroupKey: analyze.IncidentGroup(inc), Detail: fmt.Sprintf("incident %d: %s spike, peak %.0f%%", inc.ID, inc.Cause, inc.PeakCPUPct), Text: analyze.IncidentText(inc, false)})
	case analyze.ChangeClosed:
		a.emit(model.Event{At: now, Kind: model.EventIncidentClosed, Severity: model.SeverityInfo, GroupKey: analyze.IncidentGroup(inc), Detail: fmt.Sprintf("incident %d closed after %s, peak %.0f%%", inc.ID, inc.EndedAt.Sub(inc.StartedAt).Round(time.Second), inc.PeakCPUPct), Text: analyze.IncidentText(inc, true)})
	}
}

func run(ctx context.Context, cfg, base config.Config) error {
	a, err := newAgent(cfg, base)
	if err != nil {
		return err
	}
	ln, err := ipc.ListenUnix(cfg.Agent.SocketPath, 0o660, socketGroup(cfg.Agent.SocketGroup))
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(cfg.Agent.SocketPath) }()
	if a.store != nil {
		defer func() { _ = a.store.Close() }()
		go a.writer.Run(ctx)
	}
	slog.Info("agent started", "socket_path", cfg.Agent.SocketPath, "proc_root", cfg.Agent.ProcRoot, "fast_interval", cfg.Agent.FastInterval)

	go a.dispatch.Run(ctx)
	go a.runEvents(ctx)
	go a.reconcileActions(ctx)
	if prev := a.previousVersion(ctx); prev != "" && prev != version {
		a.emit(model.Event{At: a.startedAt, Kind: model.EventAgentUpdated, Severity: model.SeverityWarning, Detail: "vpswatch updated from " + prev + " to " + version,
			Text: model.Text{AR: "تم تحديث vpswatch من " + prev + " إلى " + version, EN: "vpswatch was updated from " + prev + " to " + version}})
	}
	a.emit(model.Event{At: a.startedAt, Kind: model.EventAgentStarted, Severity: model.SeverityInfo, Detail: "agent " + version + " started",
		Text: model.Text{AR: "بدأ برنامج المراقبة (الإصدار " + version + ")", EN: "The monitoring agent started (version " + version + ")"}})
	go a.collector.Run(ctx, cfg.Agent.FastInterval, a.observe)
	go a.runFileAudit(ctx)
	go a.runWatch(ctx)
	go a.runInventory(ctx)
	go a.runPM2Aliases(ctx)
	go a.runTraffic(ctx)
	go a.runApps(ctx)
	go a.runTrafficDays(ctx)
	go a.runSites(ctx)
	go a.runPosture(ctx)
	go a.runEvaluate(ctx)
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

func (a *agent) previousVersion(ctx context.Context) string {
	if a.store == nil {
		return ""
	}
	e, ok, err := a.store.LastEvent(ctx, model.EventAgentStarted)
	if err != nil || !ok {
		return ""
	}
	v, _ := strings.CutPrefix(e.Detail, "agent ")
	v, _ = strings.CutSuffix(v, " started")
	return v
}
