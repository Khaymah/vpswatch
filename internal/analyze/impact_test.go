package analyze

import (
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestSiteErrors_FlagsOnlyAClearRiseInTheSpikeHour(t *testing.T) {
	base := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	hours := func(spike int) []model.HourTraffic {
		var out []model.HourTraffic
		for i := 0; i < 6; i++ {
			out = append(out, model.HourTraffic{At: base.Add(time.Duration(i) * time.Hour), Requests: 500, Errors5xx: 2})
		}
		out[3].Errors5xx = spike
		return out
	}
	start := base.Add(3*time.Hour + 17*time.Minute)
	if errs, usual, ok := SiteErrors(start, start, hours(40)); !ok || errs != 40 || usual != 2 {
		t.Errorf("rise not flagged: %d %d %v", errs, usual, ok)
	}
	if errs, _, ok := SiteErrors(base.Add(2*time.Hour+50*time.Minute), base.Add(4*time.Hour+10*time.Minute), hours(40)); !ok || errs != 40 {
		t.Errorf("a burst in a later hour of a long spike was missed: %d %v", errs, ok)
	}
	if _, _, ok := SiteErrors(start, start, hours(5)); ok {
		t.Error("a small rise must not count")
	}
	if _, _, ok := SiteErrors(base.Add(48*time.Hour), base.Add(48*time.Hour), hours(40)); ok {
		t.Error("an hour outside the window must not count")
	}
	if _, _, ok := SiteErrors(start, start, hours(40)[2:5]); ok {
		t.Error("too few other hours to compare")
	}
}

func TestImpactEvent_KeepsFailuresNotChanges(t *testing.T) {
	if !ImpactEvent(model.Event{Kind: model.EventUnitFailed}) || ImpactEvent(model.Event{Kind: model.EventSettingsChanged}) || ImpactEvent(model.Event{Kind: model.EventIncidentOpened}) {
		t.Error("wrong kinds")
	}
}
