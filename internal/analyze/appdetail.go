package analyze

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	maxAppProcs      = 60
	heatmapMinSpan   = 24 * time.Hour
	burstMinErrors   = 10
	burstMinSharePct = 5.0
	triggerWindow    = 10 * time.Minute
)

type AppAnalysisInput struct {
	Now               time.Time
	App               model.App
	Procs             []model.Proc
	Groups            []model.Group
	History           []model.GroupPoint
	Stats             GroupStats
	HostMemAvailBytes uint64
	FileAudit         model.FileAudit
	Traffic           []model.HourTraffic
	Events            []model.Event
}

func procName(p model.Proc) string {
	if len(p.Cmdline) > 0 {
		return model.PlainText(strings.Join(p.Cmdline, " "), 160)
	}
	return p.Comm
}

func appProcesses(app model.App, procs []model.Proc, groups []model.Group) []model.AppProc {
	want := map[model.ProcKey]bool{}
	keys := map[string]bool{}
	for _, k := range app.GroupKeys {
		keys[k] = true
	}
	for _, g := range groups {
		if !keys[g.Key] {
			continue
		}
		for _, k := range g.Procs {
			want[k] = true
		}
	}
	byPID := map[int32]model.Proc{}
	children := map[int32][]int32{}
	for _, p := range procs {
		if want[p.Key] {
			byPID[p.Key.PID] = p
		}
	}
	var roots []int32
	for pid, p := range byPID {
		if _, ok := byPID[p.PPID]; ok && p.PPID != pid {
			children[p.PPID] = append(children[p.PPID], pid)
		} else {
			roots = append(roots, pid)
		}
	}
	byUse := func(list []int32) {
		sort.Slice(list, func(i, j int) bool {
			a, b := byPID[list[i]], byPID[list[j]]
			if a.RSSBytes != b.RSSBytes {
				return a.RSSBytes > b.RSSBytes
			}
			return a.Key.PID < b.Key.PID
		})
	}
	out := []model.AppProc{}
	var walk func(pid int32, depth int)
	walk = func(pid int32, depth int) {
		if len(out) >= maxAppProcs || depth > 8 {
			return
		}
		p := byPID[pid]
		out = append(out, model.AppProc{PID: pid, PPID: p.PPID, Depth: depth, Name: procName(p), CPUPct: p.CPUPct, RSSBytes: p.RSSBytes, Threads: p.ThreadCount, FDs: p.FDCount, StartedAt: p.StartedAt})
		kids := children[pid]
		byUse(kids)
		for _, k := range kids {
			walk(k, depth+1)
		}
	}
	byUse(roots)
	for _, r := range roots {
		walk(r, 0)
	}
	return out
}

func heatmap(points []model.GroupPoint) (grid [7][24]float64, n [7][24]int) {
	for _, p := range points {
		t := p.At.Local()
		d, h := int(t.Weekday()), t.Hour()
		grid[d][h] += p.CPUPct
		n[d][h]++
	}
	for d := range grid {
		for h := range grid[d] {
			if n[d][h] > 0 {
				grid[d][h] /= float64(n[d][h])
			}
		}
	}
	return grid, n
}

func pattern(points []model.GroupPoint) (kind string, peak int, text model.Text) {
	if len(points) < 2 || points[len(points)-1].At.Sub(points[0].At) < heatmapMinSpan {
		return model.PatternUnknown, -1, model.Text{AR: "نحتاج يوماً كاملاً من المراقبة على الأقل لمعرفة نمط الاستهلاك.", EN: "At least one full day of history is needed to see a pattern."}
	}
	var byHour [24]float64
	var nHour [24]int
	values := make([]float64, 0, len(points))
	sum := 0.0
	for _, p := range points {
		h := p.At.Local().Hour()
		byHour[h] += p.CPUPct
		nHour[h]++
		values = append(values, p.CPUPct)
		sum += p.CPUPct
	}
	avg := sum / float64(len(values))
	sort.Float64s(values)
	p95 := values[int(math.Ceil(float64(len(values))*0.95))-1]
	peak, peakAvg := -1, 0.0
	for h := range byHour {
		if nHour[h] == 0 {
			continue
		}
		if v := byHour[h] / float64(nHour[h]); v > peakAvg {
			peak, peakAvg = h, v
		}
	}
	switch {
	case avg < 1 && p95 < 5:
		return model.PatternQuiet, -1, model.Text{AR: "هادئ معظم الوقت: متوسط استهلاكه للمعالج أقل من 1%.", EN: "Quiet most of the time: its average CPU use is under 1%."}
	case peak >= 0 && peakAvg >= 5 && peakAvg >= 3*avg:
		return model.PatternPeak, peak, model.Text{
			AR: fmt.Sprintf("يرتفع غالباً حول الساعة %d:00 (متوسط %.0f%% مقابل %.1f%% في باقي اليوم). ابحث عن مهمة مجدولة أو زيارات في هذا الوقت.", peak, peakAvg, avg),
			EN: fmt.Sprintf("It usually rises around %d:00 (%.0f%% on average against %.1f%% for the day). Look for a scheduled job or traffic at that time.", peak, peakAvg, avg),
		}
	case avg >= 20 && p95 <= 2*avg:
		return model.PatternSteady, -1, model.Text{
			AR: fmt.Sprintf("مرتفع طوال الوقت (متوسط %.0f%%)، وليس مرتبطاً بساعة معينة. هذا نمط حلقة لا تنتهي أو عمل مستمر.", avg),
			EN: fmt.Sprintf("High all the time (%.0f%% on average), not tied to an hour. That is the shape of an endless loop or constant work.", avg),
		}
	}
	return model.PatternMixed, peak, model.Text{
		AR: fmt.Sprintf("استهلاك متغيّر بلا نمط ثابت (متوسط %.1f%%، وأعلى 5%% من الوقت فوق %.0f%%).", avg, p95),
		EN: fmt.Sprintf("Variable use with no fixed pattern (%.1f%% on average, above %.0f%% for the top 5%% of the time).", avg, p95),
	}
}

func memoryTrend(st GroupStats, availBytes uint64) model.MemoryTrend {
	perDay := st.AnonSlope.PerHour * 24
	m := model.MemoryTrend{GrowthBytesPerDay: perDay, R2: st.AnonSlope.R2}
	switch {
	case st.Span < 6*time.Hour:
		m.Text = model.Text{AR: "لا يوجد سجل كافٍ بعد للحكم على نمو الذاكرة.", EN: "Not enough history yet to judge memory growth."}
	case perDay >= float64(mib) && st.AnonSlope.R2 >= 0.6:
		m.Growing = true
		if availBytes > 0 {
			m.DaysUntilPressure = float64(availBytes) / perDay
		}
		m.Text = model.Text{
			AR: fmt.Sprintf("ذاكرته تزيد نحو %s يومياً بشكل ثابت. بهذا المعدل تمتلئ ذاكرة السيرفر المتاحة خلال %.0f يوماً تقريباً، وإعادة تشغيله تعيدها للبداية.", humanBytes(uint64(perDay)), m.DaysUntilPressure),
			EN: fmt.Sprintf("Its memory grows about %s a day, steadily. At this rate the server's free memory is used up in about %.0f days; a restart resets it.", humanBytes(uint64(perDay)), m.DaysUntilPressure),
		}
	default:
		m.Text = model.Text{AR: "ذاكرته مستقرة ولا تزيد مع الوقت.", EN: "Its memory is stable and does not grow over time."}
	}
	return m
}

func appDisk(app model.App, audit model.FileAudit) model.AppDisk {
	keys := map[string]bool{}
	for _, k := range app.GroupKeys {
		keys[k] = true
	}
	under := func(p string) bool {
		return app.Dir != "" && app.Dir != "/" && (p == app.Dir || strings.HasPrefix(p, strings.TrimSuffix(app.Dir, "/")+"/"))
	}
	d := model.AppDisk{Paths: []model.PathUsage{}, Waste: []model.Waste{}}
	for _, p := range audit.Paths {
		if (p.GroupKey != "" && keys[p.GroupKey]) || under(p.Path) {
			d.Paths = append(d.Paths, p)
			d.TotalBytes += p.Bytes
			if p.HasGrowth {
				d.HasGrowth = true
				d.GrowthBytes7d += p.GrowthBytes7d
			}
		}
	}
	for _, w := range audit.Waste {
		if (w.GroupKey != "" && keys[w.GroupKey]) || under(w.Path) {
			d.Waste = append(d.Waste, w)
		}
	}
	sort.Slice(d.Paths, func(i, j int) bool { return d.Paths[i].Bytes > d.Paths[j].Bytes })
	return d
}

func errorBursts(traffic []model.HourTraffic) []model.HourTraffic {
	out := []model.HourTraffic{}
	for _, h := range traffic {
		if h.Errors5xx >= burstMinErrors && float64(h.Errors5xx)*100 >= burstMinSharePct*float64(h.Requests) {
			out = append(out, h)
		}
	}
	return out
}

func AppAnalysis(in AppAnalysisInput) model.AppAnalysis {
	out := model.AppAnalysis{AppID: in.App.ID, At: in.Now, Processes: appProcesses(in.App, in.Procs, in.Groups), Traffic: in.Traffic, Timeline: in.Events, LogErrors: []model.LogErrorGroup{}, ErrorHours: []model.HourCount{}, PHPSlow: model.PHPSlow{Top: []model.PHPSlowFunc{}}}
	out.Heatmap, out.HeatmapSamples = heatmap(in.History)
	out.Pattern, out.PeakHour, out.PatternText = pattern(in.History)
	out.Memory = memoryTrend(in.Stats, in.HostMemAvailBytes)
	out.Disk = appDisk(in.App, in.FileAudit)
	out.ErrorBursts = errorBursts(in.Traffic)
	if out.Traffic == nil {
		out.Traffic = []model.HourTraffic{}
	}
	if out.Timeline == nil {
		out.Timeline = []model.Event{}
	}
	return out
}

func cronField(spec string, value, lo, hi int) bool {
	for _, part := range strings.Split(spec, ",") {
		rng, stepStr, hasStep := strings.Cut(part, "/")
		step := 1
		if hasStep {
			n, err := strconv.Atoi(stepStr)
			if err != nil || n < 1 {
				return false
			}
			step = n
		}
		from, to := lo, hi
		if rng != "*" {
			a, b, isRange := strings.Cut(rng, "-")
			n, err := strconv.Atoi(a)
			if err != nil {
				return false
			}
			from, to = n, n
			if isRange {
				m, err := strconv.Atoi(b)
				if err != nil {
					return false
				}
				to = m
			} else if hasStep {
				to = hi
			}
		}
		if value >= from && value <= to && (value-from)%step == 0 {
			return true
		}
	}
	return false
}

func CronMatches(schedule string, t time.Time) bool {
	f := strings.Fields(schedule)
	switch schedule {
	case "@hourly":
		f = []string{"0", "*", "*", "*", "*"}
	case "@daily", "@midnight":
		f = []string{"0", "0", "*", "*", "*"}
	case "@weekly":
		f = []string{"0", "0", "*", "*", "0"}
	case "@monthly":
		f = []string{"0", "0", "1", "*", "*"}
	}
	if len(f) != 5 {
		return false
	}
	t = t.Local()
	dow := int(t.Weekday())
	return cronField(f[0], t.Minute(), 0, 59) && cronField(f[1], t.Hour(), 0, 23) && cronField(f[2], t.Day(), 1, 31) &&
		cronField(f[3], int(t.Month()), 1, 12) && (cronField(f[4], dow, 0, 7) || (dow == 0 && cronField(f[4], 7, 0, 7)))
}

type TriggerInput struct {
	Start   time.Time
	App     string
	Cron    []model.CronEntry
	Traffic []model.HourTraffic
	Events  []model.Event
}

var changeKinds = map[string]bool{model.EventAppDeployed: true, model.EventAppRestarted: true, model.EventPackagesChanged: true, model.EventFileChanged: true, model.EventSettingsChanged: true, model.EventAgentUpdated: true}

func IncidentTrigger(in TriggerInput) model.Trigger {
	name := in.App
	if name == "" {
		name = "السيرفر"
	}
	for _, c := range in.Cron {
		for _, at := range []time.Time{in.Start, in.Start.Add(-time.Minute)} {
			if CronMatches(c.Schedule, at) {
				return model.Trigger{Kind: model.TriggerCron, Evidence: []string{c.Schedule + " " + c.Command},
					Text: model.Text{AR: "بدأ الارتفاع في نفس دقيقة تشغيل مهمة مجدولة، فهي السبب المرجّح.", EN: "The spike started in the minute a scheduled job runs, so that job is the likely cause."}}
			}
		}
	}
	for _, e := range in.Events {
		if changeKinds[e.Kind] && !e.At.After(in.Start) && in.Start.Sub(e.At) <= triggerWindow {
			ev := e.Text.EN
			if ev == "" {
				ev = e.Detail
			}
			return model.Trigger{Kind: model.TriggerChange, Evidence: []string{e.At.UTC().Format(time.RFC3339) + " " + ev},
				Text: model.Text{AR: "حدث تغيير قبل الارتفاع بدقائق: " + pickAR(e) + ".", EN: "Something changed minutes before the spike: " + ev + "."}}
		}
	}
	hour := in.Start.Truncate(time.Hour)
	var at int
	var others []int
	for _, h := range in.Traffic {
		if h.At.Equal(hour) {
			at = h.Requests
		} else if h.Requests > 0 {
			others = append(others, h.Requests)
		}
	}
	if len(others) >= 3 {
		sort.Ints(others)
		median := others[len(others)/2]
		if at >= 100 && at >= 2*median {
			return model.Trigger{Kind: model.TriggerTraffic, Evidence: []string{fmt.Sprintf("%d requests in that hour, median %d", at, median)},
				Text: model.Text{AR: fmt.Sprintf("زادت الزيارات في تلك الساعة إلى %d طلب، والمعتاد %d. الارتفاع سببه ضغط الزوار.", at, median), EN: fmt.Sprintf("Traffic rose to %d requests in that hour against a usual %d. The spike follows visitor load.", at, median)}}
		}
	}
	return model.Trigger{Kind: model.TriggerUnknown, Evidence: []string{},
		Text: model.Text{AR: "لم نجد مهمة مجدولة ولا تغييراً ولا زيادة في الزيارات وقت الارتفاع. السبب على الأرجح داخل " + name + " نفسه (حلقة أو عمل ثقيل).", EN: "No scheduled job, change or traffic increase lines up with the spike. The cause is most likely inside " + in.App + " itself (a loop or heavy work)."}}
}

func pickAR(e model.Event) string {
	if e.Text.AR != "" {
		return e.Text.AR
	}
	return e.Detail
}
