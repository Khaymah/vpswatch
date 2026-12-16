package analyze

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	activeCPUPct  = 0.5
	recentRequest = 24 * time.Hour
)

type ServicesInput struct {
	Groups    []model.Group
	Stats     map[string]GroupStats
	Inventory model.Inventory
	Findings  []model.Finding
	Now       time.Time
}

func Services(in ServicesInput) []model.ServiceReport {
	units := map[string]model.Unit{}
	for _, u := range in.Inventory.Units {
		units[u.Name] = u
	}
	timersFor := map[string][]model.Timer{}
	for _, t := range in.Inventory.Timers {
		timersFor[t.Activates] = append(timersFor[t.Activates], t)
	}
	findingsFor := map[string][]model.Finding{}
	for _, f := range in.Findings {
		findingsFor[f.GroupKey] = append(findingsFor[f.GroupKey], f)
	}
	listening := map[uint16]bool{}
	running := map[string]bool{}
	var out []model.ServiceReport
	for _, g := range in.Groups {
		if g.Kind == model.KindKernel {
			continue
		}
		running[g.Key] = true
		for _, p := range g.Ports {
			listening[p] = true
		}
		r := model.ServiceReport{
			GroupKey: g.Key, Kind: g.Kind, Unit: g.Unit, Running: true,
			CPUPct: g.CPUPct, Mem: g.Mem, Ports: g.Ports, ProcCount: len(g.Procs),
			Findings: findingsFor[g.Key],
		}
		st, hasStats := in.Stats[g.Key]
		if hasStats {
			r.AvgCPUPct, r.P95CPUPct = st.AvgCPUPct, st.P95CPUPct
		}
		var lastReq time.Time
		for _, v := range in.Inventory.Vhosts {
			if sharesPort(v.UpstreamPorts, g.Ports) {
				r.Vhosts = append(r.Vhosts, vhostName(v))
				if v.LastRequestAt.After(lastReq) {
					lastReq = v.LastRequestAt
				}
			}
		}
		var lastTimer time.Time
		for _, t := range timersFor[g.Unit] {
			r.Timers = append(r.Timers, t.Name)
			if t.LastRunAt.After(lastTimer) {
				lastTimer = t.LastRunAt
			}
		}
		if u, ok := units[g.Unit]; ok {
			r.NRestarts, r.State = u.NRestarts, u.ActiveState+"/"+u.SubState
		}
		r.Usage, r.UsageReason = usageOf(g, st, hasStats, lastReq, lastTimer, in.Now)
		r.Verdict = verdictOf(r.Findings, hasStats)
		out = append(out, r)
	}
	out = append(out, deadServices(in, running, listening, findingsFor)...)
	sort.Slice(out, func(i, j int) bool { return out[i].GroupKey < out[j].GroupKey })
	return out
}

func verdictOf(findings []model.Finding, hasStats bool) model.Verdict {
	if len(findings) == 0 && !hasStats {
		return model.VerdictUnknown
	}
	return WorstVerdict(findings)
}

func usageOf(g model.Group, st GroupStats, hasStats bool, lastReq, lastTimer, now time.Time) (model.Usage, string) {
	switch {
	case g.Kind == model.KindUserSession:
		return model.UsageActive, "interactive login session"
	case !lastReq.IsZero() && now.Sub(lastReq) <= recentRequest:
		return model.UsageActive, fmt.Sprintf("nginx served a request %s ago", ago(now.Sub(lastReq)))
	case !lastTimer.IsZero() && now.Sub(lastTimer) <= recentRequest:
		return model.UsageActive, fmt.Sprintf("timer fired %s ago", ago(now.Sub(lastTimer)))
	case g.Unit == "" && g.Kind != "pm2" && !strings.HasPrefix(g.Key, "pm2:"):
		return model.UsageOrphan, "running outside systemd: nothing restarts it and nothing tracks it"
	case hasStats && st.AvgCPUPct >= activeCPUPct:
		return model.UsageActive, fmt.Sprintf("%.1f%% CPU on average over %s", st.AvgCPUPct, hours(st.Span))
	case hasStats && st.Span >= 6*time.Hour:
		reason := fmt.Sprintf("%.2f%% CPU on average over %s", st.AvgCPUPct, hours(st.Span))
		if !lastReq.IsZero() {
			reason += fmt.Sprintf(", last request %s ago", ago(now.Sub(lastReq)))
		}
		return model.UsageIdle, reason
	case g.CPUPct >= activeCPUPct:
		return model.UsageActive, fmt.Sprintf("%.1f%% CPU now (not enough history yet)", g.CPUPct)
	}
	return model.UsageUnknown, "not enough history yet"
}

func deadServices(in ServicesInput, running map[string]bool, listening map[uint16]bool, findingsFor map[string][]model.Finding) []model.ServiceReport {
	var out []model.ServiceReport
	for _, u := range in.Inventory.Units {
		if running[u.Name] || u.ActiveState != "failed" {
			continue
		}
		out = append(out, model.ServiceReport{GroupKey: u.Name, Unit: u.Name, Kind: model.KindUnknown, Usage: model.UsageDead,
			UsageReason: "unit is in failed state", State: u.ActiveState + "/" + u.SubState, NRestarts: u.NRestarts,
			Verdict: model.VerdictUnstable, Findings: findingsFor[u.Name]})
	}
	for _, v := range in.Inventory.Vhosts {
		var dead []string
		for _, p := range v.UpstreamPorts {
			if !listening[p] {
				dead = append(dead, fmt.Sprintf(":%d", p))
			}
		}
		if len(dead) == 0 {
			continue
		}
		out = append(out, model.ServiceReport{GroupKey: "vhost:" + vhostName(v), Kind: "nginx-vhost", Usage: model.UsageDead,
			UsageReason: fmt.Sprintf("nginx proxies to %s but nothing listens there (%s)", strings.Join(dead, ", "), v.File),
			Vhosts:      []string{vhostName(v)}})
	}
	for _, a := range in.Inventory.PM2 {
		if a.Running() || running[a.Key()] {
			continue
		}
		reason := fmt.Sprintf("saved in %s's pm2 dump (%s) but the pm2 daemon is not running", a.Owner, a.Home)
		if a.DaemonRunning {
			reason = fmt.Sprintf("in %s's pm2 list but not running (stopped or errored in pm2)", a.Owner)
		}
		out = append(out, model.ServiceReport{GroupKey: a.Key(), Kind: "pm2", Usage: model.UsageDead, UsageReason: reason})
	}
	return out
}

func sharesPort(a, b []uint16) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

func vhostName(v model.Vhost) string {
	if len(v.ServerNames) > 0 && v.ServerNames[0] != "_" {
		return v.ServerNames[0]
	}
	if stem := strings.TrimSuffix(path.Base(v.File), ".conf"); v.File != "" && stem != "" {
		return stem
	}
	if len(v.Listen) > 0 {
		return "listen " + v.Listen[0]
	}
	return v.File
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return hours(d.Truncate(time.Hour))
	}
}

type RestartTracker struct {
	window time.Duration
	seen   map[string][]restartMark
}

type restartMark struct {
	at time.Time
	n  int
}

func NewRestartTracker(window time.Duration) *RestartTracker {
	return &RestartTracker{window: window, seen: map[string][]restartMark{}}
}

func (r *RestartTracker) Observe(now time.Time, units []model.Unit) {
	for _, u := range units {
		r.seen[u.Name] = append(r.seen[u.Name], restartMark{now, u.NRestarts})
		marks := r.seen[u.Name]
		for len(marks) > 1 && now.Sub(marks[0].at) > r.window {
			marks = marks[1:]
		}
		r.seen[u.Name] = marks
	}
}

func (r *RestartTracker) InWindow(unit string) int {
	marks := r.seen[unit]
	if len(marks) == 0 {
		return 0
	}
	d := marks[len(marks)-1].n - marks[0].n
	if d < 0 {
		return marks[len(marks)-1].n
	}
	return d
}
