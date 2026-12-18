package analyze

import (
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

var recurNow = time.Date(2026, 12, 18, 16, 0, 0, 0, time.Local)

func at(h, m int, daysAgo int) time.Time {
	return time.Date(2026, 12, 18-daysAgo, h, m, 20, 0, time.Local)
}

func TestRecurrence_HourlyAtMinute17(t *testing.T) {
	starts := []time.Time{at(9, 17, 0), at(10, 18, 0), at(11, 17, 0), at(12, 16, 0), at(13, 17, 0), at(14, 17, 0), at(14, 41, 0)}
	r, ok := Recurrence(starts, recurNow)
	if !ok || r.Kind != model.RecurHourly || r.Minute != 17 || r.Count24h != 7 {
		t.Fatalf("got %+v %v", r, ok)
	}
	if !strings.Contains(r.Text.AR, "الدقيقة 17") || !strings.Contains(r.Text.EN, "minute 17") {
		t.Errorf("text %+v", r.Text)
	}
}

func TestRecurrence_IntervalSurvivesAMissedRun(t *testing.T) {
	var starts []time.Time
	for _, m := range []int{0, 5, 10, 20, 25, 30, 35} {
		starts = append(starts, at(15, m, 0))
	}
	r, ok := Recurrence(starts, recurNow)
	if !ok || r.Kind != model.RecurInterval || r.EveryMin != 5 {
		t.Fatalf("got %+v %v", r, ok)
	}
}

func TestRecurrence_DailyAtThree(t *testing.T) {
	starts := []time.Time{at(3, 0, 4), at(3, 1, 3), at(2, 59, 2), at(3, 2, 1), at(3, 0, 0)}
	r, ok := Recurrence(starts, recurNow)
	if !ok || r.Kind != model.RecurDaily || r.Hour != 3 || r.Minute != 0 || r.Days != 5 || r.Count24h != 1 {
		t.Fatalf("got %+v %v", r, ok)
	}
	if !strings.Contains(r.Text.AR, "03:00") {
		t.Errorf("text %+v", r.Text)
	}
}

func TestRecurrence_NoPatternForScatteredOrFewOrOld(t *testing.T) {
	cases := map[string][]time.Time{
		"scattered": {at(1, 3, 0), at(4, 41, 0), at(6, 12, 0), at(9, 55, 0), at(13, 29, 0)},
		"two":       {at(9, 17, 0), at(10, 17, 0)},
		"old":       {at(9, 17, 9), at(10, 17, 9), at(11, 17, 9), at(12, 17, 9)},
	}
	for name, starts := range cases {
		if r, ok := Recurrence(starts, recurNow); ok {
			t.Errorf("%s: got %+v", name, r)
		}
	}
}

func TestRecurringSpikes_OneItemPerRepeatingGroup(t *testing.T) {
	inc := func(group string, ts time.Time) model.Incident {
		return model.Incident{StartedAt: ts, Culprits: []model.Culprit{{GroupKey: group}}}
	}
	var list []model.Incident
	for h := 9; h <= 14; h++ {
		list = append(list, inc("cron.service", at(h, 17, 0)))
	}
	list = append(list, inc("app.service", at(2, 3, 0)), inc("app.service", at(7, 44, 0)), model.Incident{StartedAt: at(8, 0, 0)})
	i, ok := recurringSpikes(InsightsInput{Now: recurNow, Incidents: list})
	if !ok || len(i.Items) != 1 || i.Items[0].Subject != subjectOf("cron.service") || i.Severity != model.SeverityInfo {
		t.Fatalf("got %+v %v", i, ok)
	}
	if _, ok := recurringSpikes(InsightsInput{Now: recurNow.Add(time.Hour), Incidents: list}); !ok {
		t.Error("an hourly pattern must stay while its next runs are due")
	}
	if _, ok := recurringSpikes(InsightsInput{Now: recurNow.Add(6 * time.Hour), Incidents: list}); ok {
		t.Error("an hourly pattern that stopped three hours ago must go away")
	}
}

func TestRecurringSpikes_DailyStaysBetweenRuns(t *testing.T) {
	var list []model.Incident
	for d := 4; d >= 0; d-- {
		list = append(list, model.Incident{StartedAt: at(3, 0, d), Culprits: []model.Culprit{{GroupKey: "backup.service"}}})
	}
	if _, ok := recurringSpikes(InsightsInput{Now: at(2, 50, -1), Incidents: list}); !ok {
		t.Error("a daily job must not vanish the day after it ran")
	}
}
