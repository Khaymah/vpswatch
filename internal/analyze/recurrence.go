package analyze

import (
	"fmt"
	"sort"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	recurMin       = 3
	recurShare     = 0.7
	recurWindow    = 7 * 24 * time.Hour
	minuteSlackMin = 2
	dailySlackMin  = 5
)

func IncidentGroup(i model.Incident) string {
	if len(i.Culprits) == 0 {
		return ""
	}
	return i.Culprits[0].GroupKey
}

func Recurrence(starts []time.Time, now time.Time) (model.Recurrence, bool) {
	var ts []time.Time
	for _, t := range starts {
		if !t.After(now) && now.Sub(t) <= recurWindow {
			ts = append(ts, t.Local())
		}
	}
	if len(ts) < recurMin {
		return model.Recurrence{}, false
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
	r := model.Recurrence{Count: len(ts), LastAt: ts[len(ts)-1]}
	for _, t := range ts {
		if now.Sub(t) <= 24*time.Hour {
			r.Count24h++
		}
	}
	if every, ok := interval(ts); ok {
		r.Kind, r.EveryMin = model.RecurInterval, every
	} else if h, m, days, ok := daily(ts); ok {
		r.Kind, r.Hour, r.Minute, r.Days = model.RecurDaily, h, m, days
	} else if m, ok := hourly(ts); ok {
		r.Kind, r.Minute = model.RecurHourly, m
	} else {
		return model.Recurrence{}, false
	}
	r.Text = recurrenceText(r)
	return r, true
}

func interval(ts []time.Time) (int, bool) {
	gaps := make([]float64, 0, len(ts)-1)
	for i := 1; i < len(ts); i++ {
		gaps = append(gaps, ts[i].Sub(ts[i-1]).Minutes())
	}
	sorted := append([]float64(nil), gaps...)
	sort.Float64s(sorted)
	g := sorted[len(sorted)/2]
	if g < 2 || g >= 50 {
		return 0, false
	}
	slack := max(1, g*0.1)
	fit := 0
	for _, d := range gaps {
		for k := 1.0; k <= 3; k++ {
			if d >= k*g-slack && d <= k*g+slack {
				fit++
				break
			}
		}
	}
	if float64(fit) < recurShare*float64(len(gaps)) {
		return 0, false
	}
	return int(g + 0.5), true
}

func circularDist(a, b, mod int) int {
	d := (a - b + mod) % mod
	return min(d, mod-d)
}

func modeWithin(values []int, mod, slack int) (int, int) {
	best, bestN := 0, 0
	for _, c := range values {
		n := 0
		for _, v := range values {
			if circularDist(v, c, mod) <= slack {
				n++
			}
		}
		if n > bestN {
			best, bestN = c, n
		}
	}
	return best, bestN
}

func daily(ts []time.Time) (int, int, int, bool) {
	mins := make([]int, len(ts))
	days := map[string]bool{}
	for i, t := range ts {
		mins[i] = t.Hour()*60 + t.Minute()
	}
	at, n := modeWithin(mins, 24*60, dailySlackMin)
	for i, t := range ts {
		if circularDist(mins[i], at, 24*60) <= dailySlackMin {
			days[t.Format(time.DateOnly)] = true
		}
	}
	if len(days) < recurMin || float64(n) < recurShare*float64(len(ts)) {
		return 0, 0, 0, false
	}
	return at / 60, at % 60, len(days), true
}

func hourly(ts []time.Time) (int, bool) {
	mins := make([]int, len(ts))
	for i, t := range ts {
		mins[i] = t.Minute()
	}
	m, n := modeWithin(mins, 60, minuteSlackMin)
	hours := map[string]bool{}
	for i, t := range ts {
		if circularDist(mins[i], m, 60) <= minuteSlackMin {
			hours[t.Format("2006-01-02T15")] = true
		}
	}
	if len(hours) < recurMin || float64(n) < recurShare*float64(len(ts)) {
		return 0, false
	}
	return m, true
}

func recurrenceText(r model.Recurrence) model.Text {
	times24 := model.Text{
		AR: arCount(r.Count24h, "مرة واحدة", "مرتين", "مرات", "مرة") + " في آخر 24 ساعة",
		EN: fmt.Sprintf("%d times in the last 24 hours", r.Count24h),
	}
	switch r.Kind {
	case model.RecurInterval:
		return model.Text{
			AR: fmt.Sprintf("يتكرر كل %d دقيقة تقريباً، %s", r.EveryMin, times24.AR),
			EN: fmt.Sprintf("Repeats about every %d minutes, %s", r.EveryMin, times24.EN),
		}
	case model.RecurHourly:
		return model.Text{
			AR: fmt.Sprintf("يتكرر كل ساعة عند الدقيقة %d تقريباً، %s", r.Minute, times24.AR),
			EN: fmt.Sprintf("Repeats every hour at about minute %d, %s", r.Minute, times24.EN),
		}
	}
	return model.Text{
		AR: fmt.Sprintf("يتكرر كل يوم نحو الساعة %02d:%02d بتوقيت السيرفر، في %s من آخر 7 أيام", r.Hour, r.Minute, arCount(r.Days, "يوم واحد", "يومين", "أيام", "يوماً")),
		EN: fmt.Sprintf("Repeats every day at about %02d:%02d server time, on %d of the last 7 days", r.Hour, r.Minute, r.Days),
	}
}

func GroupRecurrence(incidents []model.Incident, group string, now time.Time) (model.Recurrence, bool) {
	if group == "" {
		return model.Recurrence{}, false
	}
	var starts []time.Time
	for _, i := range incidents {
		if IncidentGroup(i) == group {
			starts = append(starts, i.StartedAt)
		}
	}
	return Recurrence(starts, now)
}

func recurringSpikes(in InsightsInput) (model.Insight, bool) {
	i := model.Insight{Kind: InsightRecurring, Severity: model.SeverityInfo, Confidence: 0.7}
	starts := map[string][]time.Time{}
	for _, inc := range in.Incidents {
		if g := IncidentGroup(inc); g != "" {
			starts[g] = append(starts[g], inc.StartedAt)
		}
	}
	groups := make([]string, 0, len(starts))
	for g := range starts {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	byGroup := AppOfGroup(in.Apps)
	for _, g := range groups {
		r, ok := Recurrence(starts[g], in.Now)
		if !ok || !recurActive(r, in.Now) {
			continue
		}
		i.Items = append(i.Items, model.InsightItem{Subject: subjectOf(g), AppID: byGroup[g], Detail: r.Text})
	}
	n := len(i.Items)
	if n == 0 {
		return i, false
	}
	i.Title = model.Text{
		AR: arCount(n, "ارتفاع في المعالج يتكرر في موعد ثابت", "ارتفاعان في المعالج يتكرران في مواعيد ثابتة", "ارتفاعات في المعالج تتكرر في مواعيد ثابتة", "ارتفاعاً في المعالج يتكرر في مواعيد ثابتة"),
		EN: fmt.Sprintf("%d CPU spike(s) repeat on a fixed schedule", n),
	}
	i.Why = model.Text{
		AR: "حين يتكرر الارتفاع في نفس الموعد، فالسبب غالباً مهمة مجدولة (cron أو timer) وليس زيارات أو عطلاً.",
		EN: "When a spike repeats at the same time, the cause is usually a scheduled job (cron or a timer), not traffic or a fault.",
	}
	i.Action = model.Text{
		AR: "افتح صفحة المعالج لترى كل مرة، وقارن الموعد بالمهام المجدولة في صفحة السجلات. وإن كان الارتفاع يزعجك، انقل المهمة إلى وقت أهدأ.",
		EN: "Open the CPU page to see each occurrence, and compare the time with the scheduled jobs on the Logs page. If the spike bothers you, move the job to a quieter time.",
	}
	i.Commands = []string{"systemctl list-timers --no-pager", "sudo crontab -l", "ls /etc/cron.d"}
	return i, true
}

func recurActive(r model.Recurrence, now time.Time) bool {
	period := time.Hour
	switch r.Kind {
	case model.RecurInterval:
		period = time.Duration(r.EveryMin) * time.Minute
	case model.RecurDaily:
		period = 24 * time.Hour
	}
	return now.Sub(r.LastAt) <= 3*period
}
