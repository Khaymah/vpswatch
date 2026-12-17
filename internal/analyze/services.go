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

func usageOf(g model.Group, st GroupStats, hasStats bool, lastReq, lastTimer, now time.Time) (model.Usage, model.Text) {
	switch {
	case g.Kind == model.KindUserSession:
		return model.UsageActive, model.Text{AR: "جلسة دخول تفاعلية", EN: "interactive login session"}
	case !lastReq.IsZero() && now.Sub(lastReq) <= recentRequest:
		d := now.Sub(lastReq)
		return model.UsageActive, model.Text{AR: "خدم nginx طلباً له منذ " + arDuration(d), EN: "nginx served a request " + enDuration(d) + " ago"}
	case !lastTimer.IsZero() && now.Sub(lastTimer) <= recentRequest:
		d := now.Sub(lastTimer)
		return model.UsageActive, model.Text{AR: "عمل مؤقّته منذ " + arDuration(d), EN: "timer fired " + enDuration(d) + " ago"}
	case g.Unit == "" && g.Kind != "pm2" && !strings.HasPrefix(g.Key, "pm2:"):
		return model.UsageOrphan, model.Text{AR: "يعمل خارج systemd، فلا شيء يعيد تشغيله أو يتابعه", EN: "running outside systemd: nothing restarts it and nothing tracks it"}
	case hasStats && st.AvgCPUPct >= activeCPUPct:
		return model.UsageActive, cpuOver(st, "%.1f")
	case hasStats && st.Span >= 6*time.Hour:
		reason := cpuOver(st, "%.2f")
		if !lastReq.IsZero() {
			reason = join(reason, lastText(now, lastReq), "، ", ", ")
		}
		return model.UsageIdle, reason
	case g.CPUPct >= activeCPUPct:
		return model.UsageActive, model.Text{AR: fmt.Sprintf("%.1f%% من المعالج الآن (لا يوجد سجل كافٍ بعد)", g.CPUPct), EN: fmt.Sprintf("%.1f%% CPU now (not enough history yet)", g.CPUPct)}
	}
	return model.UsageUnknown, model.Text{AR: "لا يوجد سجل كافٍ بعد", EN: "not enough history yet"}
}

func cpuOver(st GroupStats, f string) model.Text {
	v := fmt.Sprintf(f, st.AvgCPUPct)
	return model.Text{AR: "متوسط المعالج " + v + "% خلال " + arDuration(st.Span), EN: v + "% CPU on average over " + enDuration(st.Span)}
}

func deadServices(in ServicesInput, running map[string]bool, listening map[uint16]bool, findingsFor map[string][]model.Finding) []model.ServiceReport {
	var out []model.ServiceReport
	for _, u := range in.Inventory.Units {
		if running[u.Name] || u.ActiveState != "failed" {
			continue
		}
		out = append(out, model.ServiceReport{GroupKey: u.Name, Unit: u.Name, Kind: model.KindUnknown, Usage: model.UsageDead,
			UsageReason: model.Text{AR: "الوحدة في حالة فشل", EN: "unit is in failed state"}, State: u.ActiveState + "/" + u.SubState, NRestarts: u.NRestarts,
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
			UsageReason: model.Text{
				AR: fmt.Sprintf("يحوّل nginx الطلبات إلى %s ولا شيء يستمع هناك (%s)", strings.Join(dead, "، "), v.File),
				EN: fmt.Sprintf("nginx proxies to %s but nothing listens there (%s)", strings.Join(dead, ", "), v.File),
			},
			Vhosts: []string{vhostName(v)}})
	}
	for _, a := range in.Inventory.PM2 {
		if a.Running() || running[a.Key()] {
			continue
		}
		reason := model.Text{
			AR: fmt.Sprintf("محفوظ في قائمة pm2 للمستخدم %s (%s) لكن pm2 نفسه لا يعمل", a.Owner, a.Home),
			EN: fmt.Sprintf("saved in %s's pm2 dump (%s) but the pm2 daemon is not running", a.Owner, a.Home),
		}
		if a.DaemonRunning {
			reason = model.Text{
				AR: fmt.Sprintf("في قائمة pm2 للمستخدم %s لكنه لا يعمل (أُوقف أو تعطّل داخل pm2)", a.Owner),
				EN: fmt.Sprintf("in %s's pm2 list but not running (stopped or errored in pm2)", a.Owner),
			}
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
