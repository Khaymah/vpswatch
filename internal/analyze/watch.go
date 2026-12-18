package analyze

import (
	"fmt"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	InsightWatch       = "watch"
	watchMinRequests   = 20
	watchInsightPrefix = "watch:"
)

type WatchInput struct {
	Now      time.Time
	Apps     []model.App
	Projects map[string][]string
	Watches  []model.Watch
	Since    map[string]time.Time
}

type watchReading struct {
	value   float64
	ok      bool
	subject string
	apps    []model.App
}

func Watches(in WatchInput) ([]model.Insight, map[string]time.Time) {
	byID := make(map[string]model.App, len(in.Apps))
	for _, a := range in.Apps {
		byID[a.ID] = a
	}
	since := map[string]time.Time{}
	var out []model.Insight
	for _, w := range in.Watches {
		r := readWatch(w, byID, in.Projects)
		if !r.ok || !breached(w, r.value) {
			continue
		}
		start, seen := in.Since[w.ID]
		if !seen || start.After(in.Now) {
			start = in.Now
		}
		since[w.ID] = start
		if in.Now.Sub(start) < w.For {
			continue
		}
		out = append(out, watchInsight(w, r, start))
	}
	return out, since
}

func readWatch(w model.Watch, byID map[string]model.App, projects map[string][]string) watchReading {
	var r watchReading
	if id, ok := strings.CutPrefix(w.Target, model.WatchTargetApp); ok {
		if a, found := byID[id]; found {
			r.apps, r.subject = []model.App{a}, a.Name
		}
	} else if name, ok := strings.CutPrefix(w.Target, model.WatchTargetProject); ok {
		r.subject = name
		for _, id := range projects[name] {
			if a, found := byID[id]; found {
				r.apps = append(r.apps, a)
			}
		}
	}
	if len(r.apps) == 0 {
		return r
	}
	var reqs, errs int
	traffic := false
	for _, a := range r.apps {
		switch w.Metric {
		case model.WatchRAMBytes:
			r.value += float64(a.Mem.AnonBytes)
		case model.WatchCPUPct:
			r.value += a.CPUPct
		case model.WatchDown:
			if a.State == model.AppStopped || a.State == model.AppFailed || a.State == model.AppBroken {
				r.value++
			}
		}
		for _, d := range a.Domains {
			traffic = traffic || d.HasTraffic
			reqs += d.Requests24h
			errs += d.Errors5xx24h
		}
	}
	switch w.Metric {
	case model.WatchRequests24h:
		if !traffic {
			return r
		}
		r.value = float64(reqs)
	case model.WatchErrorPct:
		if reqs < watchMinRequests {
			return r
		}
		r.value = float64(errs) * 100 / float64(reqs)
	}
	r.ok = true
	return r
}

func breached(w model.Watch, v float64) bool {
	switch {
	case w.Metric == model.WatchDown:
		return v > 0
	case w.Op == model.WatchBelow:
		return v < w.Value
	}
	return v > w.Value
}

func watchValue(metric string, v float64) string {
	switch metric {
	case model.WatchRAMBytes:
		return humanBytes(uint64(v))
	case model.WatchCPUPct, model.WatchErrorPct:
		return fmt.Sprintf("%.0f%%", v)
	}
	return fmt.Sprintf("%.0f", v)
}

func watchInsight(w model.Watch, r watchReading, start time.Time) model.Insight {
	metric := map[string]model.Text{
		model.WatchRAMBytes:    {AR: "الذاكرة", EN: "memory"},
		model.WatchCPUPct:      {AR: "المعالج", EN: "CPU"},
		model.WatchRequests24h: {AR: "زيارات آخر 24 ساعة", EN: "requests in the last 24 hours"},
		model.WatchErrorPct:    {AR: "نسبة أخطاء 5xx", EN: "5xx error rate"},
	}[w.Metric]
	op := model.Text{AR: "فوق", EN: "above"}
	if w.Op == model.WatchBelow {
		op = model.Text{AR: "تحت", EN: "below"}
	}
	now, limit := watchValue(w.Metric, r.value), watchValue(w.Metric, w.Value)
	i := model.Insight{
		ID: watchInsightPrefix + w.ID, Kind: InsightWatch, Severity: w.Severity, Since: start, Confidence: 1,
		Title: model.Text{
			AR: fmt.Sprintf("متابعة %s: %s %s %s (الآن %s)", r.subject, metric.AR, op.AR, limit, now),
			EN: fmt.Sprintf("Watch on %s: %s is %s %s (now %s)", r.subject, metric.EN, op.EN, limit, now),
		},
		Why: model.Text{
			AR: "هذه متابعة أضفتها بنفسك، وتحقق شرطها. يُغلق التنبيه وحده عندما يعود الرقم.",
			EN: "You set this watch, and its condition is met. The alert closes by itself when the number is back.",
		},
		Action: model.Text{
			AR: "افتح التطبيق وراجع ما تغيّر، أو اسأل المحادثة عن السبب. وإن لم تعد المتابعة لازمة فاحذفها من الإعدادات.",
			EN: "Open the app and check what changed, or ask the chat why. If the watch is no longer needed, delete it in Settings.",
		},
	}
	if w.Metric == model.WatchDown {
		i.Title = model.Text{AR: fmt.Sprintf("متابعة %s: متوقف", r.subject), EN: fmt.Sprintf("Watch on %s: stopped", r.subject)}
	}
	for _, a := range r.apps {
		if w.Metric == model.WatchDown && a.State != model.AppStopped && a.State != model.AppFailed && a.State != model.AppBroken {
			continue
		}
		detail := model.Text{AR: "متوقف", EN: "stopped"}
		if w.Metric != model.WatchDown {
			one := w
			one.Target = model.WatchTargetApp + a.ID
			single := readWatch(one, map[string]model.App{a.ID: a}, nil)
			if !single.ok {
				continue
			}
			v := watchValue(w.Metric, single.value)
			detail = model.Text{AR: metric.AR + ": " + v, EN: metric.EN + ": " + v}
		}
		i.Items = append(i.Items, model.InsightItem{Subject: a.Name, AppID: a.ID, Detail: detail, Since: start})
	}
	return i
}
